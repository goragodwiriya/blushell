package main

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"
)

const editLimit = 512 * 1024
const backupLimit = 10

type EditVersion struct {
	ID    string
	Saved int64
	Bytes int
}

type EditDocument struct {
	Path, Text, Revision, Mode string
	Versions                   []EditVersion
}

type editBackup struct {
	EditVersion
	name, text string
}

type editFile struct {
	text     string
	mode     os.FileMode
	uid, gid uint32
}

func (f editFile) revision() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%o:%d:%d:", f.mode, f.uid, f.gid)+f.text)))
}

func (d *Desktop) document(name string, f editFile) EditDocument {
	doc := EditDocument{name, f.text, f.revision(), f.mode.String(), []EditVersion{}}
	for _, b := range d.files.backups {
		if b.name == name {
			doc.Versions = append(doc.Versions, b.EditVersion)
		}
	}
	return doc
}

func checkEditText(text string) error {
	if len(text) > editLimit {
		return errors.New("แก้ไขไฟล์ได้สูงสุด 512 KiB")
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return errors.New("แก้ไขได้เฉพาะข้อความ UTF-8")
	}
	return nil
}

// Always read the complete file. A truncated preview must never become a draft.
func readEditFile(c *sftp.Client, name string) (editFile, error) {
	var out editFile
	if !validPath(name) {
		return out, errors.New("พาธไฟล์ไม่ถูกต้อง")
	}
	st, err := c.Lstat(name)
	if err != nil {
		return out, err
	}
	if !st.Mode().IsRegular() || st.Mode() != st.Mode().Perm() {
		return out, errors.New("เลือกไฟล์ปกติที่ไม่มีสิทธิ์พิเศษ ห้ามแก้ไขผ่านลิงก์")
	}
	canonical, err := c.RealPath(name)
	if err != nil {
		return out, err
	}
	if canonical != name {
		return out, errors.New("โปรดเปิดจากพาธจริงของไฟล์")
	}
	if st.Size() > editLimit {
		return out, errors.New("แก้ไขไฟล์ได้สูงสุด 512 KiB")
	}
	file, err := c.Open(name)
	if err != nil {
		return out, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return out, err
	}
	attr, ok := info.Sys().(*sftp.FileStat)
	if !ok || info.Mode() != st.Mode() || attr.Size > editLimit {
		return out, errors.New("ตรวจสอบสิทธิ์และขนาดไฟล์ไม่ได้")
	}
	data, err := io.ReadAll(io.LimitReader(file, editLimit+1))
	if err != nil {
		return out, err
	}
	out = editFile{string(data), info.Mode(), attr.UID, attr.GID}
	if int64(len(data)) != info.Size() {
		return editFile{}, errors.New("ขนาดไฟล์เปลี่ยนระหว่างอ่าน กรุณาเปิดใหม่")
	}
	return out, checkEditText(out.text)
}

// OpenEditor reads name for editing, as root with sudo.
func (d *Desktop) OpenEditor(name string, sudo bool) (EditDocument, error) {
	var doc EditDocument
	err := d.withFiles(sudo, func(c *sftp.Client) error {
		f, err := readEditFile(c, name)
		if err == nil {
			doc = d.document(name, f)
		}
		return err
	})
	return doc, err
}

// Reading an old version only stages text. Restoring it requires a normal save.
func (d *Desktop) EditorVersion(name, id string) (string, error) {
	d.mu.Lock()
	epoch := d.epoch
	d.mu.Unlock()
	d.files.mu.Lock()
	defer d.files.mu.Unlock()
	if d.files.epoch != epoch {
		return "", errors.New("ไม่พบสำเนาในการเชื่อมต่อนี้")
	}
	for _, b := range d.files.backups {
		if b.name == name && b.ID == id {
			return b.text, nil
		}
	}
	return "", errors.New("ไม่พบสำเนาในการเชื่อมต่อนี้")
}

func stageText(c *sftp.Client, name string, next editFile) (err error) {
	file, err := c.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if err := file.Chmod(0600); err != nil {
		return err
	}
	if _, err := file.Write([]byte(next.text)); err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	attr, ok := info.Sys().(*sftp.FileStat)
	if !ok {
		return errors.New("ตรวจสอบเจ้าของไฟล์ไม่ได้")
	}
	if attr.UID != next.uid || attr.GID != next.gid {
		if err := file.Chown(int(next.uid), int(next.gid)); err != nil {
			return err
		}
	}
	if err := file.Chmod(next.mode); err != nil {
		return err
	}
	if _, ok := c.HasExtension("fsync@openssh.com"); ok {
		if err := file.Sync(); err != nil {
			return err
		}
	}
	return nil
}

// SaveEditor replaces name with text if it still has revision. With sudo
// the root session writes it; the owner, group and mode stay the file's.
func (d *Desktop) SaveEditor(name, revision, text string, sudo bool) (EditDocument, error) {
	var doc EditDocument
	if err := checkEditText(text); err != nil {
		return doc, err
	}
	err := d.withFiles(sudo, func(c *sftp.Client) error {
		if _, ok := c.HasExtension("posix-rename@openssh.com"); !ok {
			return errors.New("SFTP เครื่องนี้ไม่รองรับ posix-rename จึงบันทึกไม่ได้")
		}
		current, err := readEditFile(c, name)
		if err != nil {
			return err
		}
		conflict := errors.New("ไฟล์บนเซิร์ฟเวอร์เปลี่ยนแล้ว ยังไม่ได้บันทึก กรุณาคัดลอกร่างที่ต้องการเก็บก่อนอ่านใหม่")
		if current.revision() != revision {
			return conflict
		}
		if current.text == text {
			doc = d.document(name, current)
			return nil
		}
		// A writable directory alone must not grant write access to the file.
		probe, err := c.OpenFile(name, os.O_WRONLY)
		if err != nil {
			return err
		}
		if err = probe.Close(); err != nil {
			return err
		}
		// Keep staged content private even when the destination is web-accessible.
		dir := path.Join(path.Dir(name), ".blu-edit-"+rand.Text())
		if err := c.Mkdir(dir); err != nil {
			return err
		}
		defer c.RemoveDirectory(dir)
		if err := c.Chmod(dir, 0700); err != nil {
			return err
		}
		tmp := path.Join(dir, "draft")
		defer c.Remove(tmp)
		next := current
		next.text = text
		if err := stageText(c, tmp, next); err != nil {
			return err
		}
		staged, err := readEditFile(c, tmp)
		if err != nil {
			return err
		}
		if staged != next {
			return errors.New("ไฟล์ชั่วคราวมีเนื้อหา เจ้าของ กลุ่ม หรือสิทธิ์ไม่ตรง จึงยกเลิกการบันทึก")
		}
		// SFTP has no compare-and-swap. Recheck immediately before rename.
		latest, err := readEditFile(c, name)
		if err != nil {
			return err
		}
		if latest != current {
			return conflict
		}
		// Keep the previous text even if the connection drops during rename.
		version := EditVersion{rand.Text(), time.Now().UnixMilli(), len(current.text)}
		d.files.backups = slices.Insert(d.files.backups, 0, editBackup{version, name, current.text})
		if len(d.files.backups) > backupLimit {
			d.files.backups = slices.Delete(d.files.backups, backupLimit, len(d.files.backups))
		}
		if err := c.PosixRename(tmp, name); err != nil {
			return err
		}
		doc = d.document(name, next)
		return nil
	})
	return doc, err
}
