# Debian / Ubuntu convention. Only manage our own named vhosts.
dir=/etc/$engine
file="$dir/sites-available/blu-$domain.conf"
link="$dir/sites-enabled/blu-$domain.conf"
root="/var/www/blu-$domain"
test -d "$dir/sites-available" && test -d "$dir/sites-enabled" || exit 1
exec 9<"$dir/sites-available"
flock -n 9 || { echo "Another site change is running" >&2; exit 1; }
check() {
  if [[ $engine == nginx ]]; then nginx -t; else apache2ctl configtest; fi
}
check
created=0 linked=0 unlinked=0 made_root=0 old=
rollback(){
  rc=$?
  trap - EXIT
  set +e
  if [[ $linked == 1 ]]; then rm -f -- "$link"; fi
  if [[ $unlinked == 1 ]]; then ln -s "$file" "$link"; fi
  if [[ -n $old ]]; then mv -f -- "$old" "$file"; fi
  if [[ $created == 1 ]]; then rm -f -- "$file"; fi
  if [[ $made_root == 1 ]]; then rmdir "$root/public" "$root" 2>/dev/null; fi
  echo 'Site change cancelled' >&2
  exit "$rc"
}
trap rollback EXIT
available(){
  # Refuse reuse of a hostname already mentioned in enabled sites.
  local item
  for item in "$dir"/sites-enabled/*; do
    [[ -e $item ]] || continue
    [[ -r $item ]] || exit 1
    if grep -Fiq -- "$1" "$item"; then echo "$1 already referenced by $item" >&2; exit 1; fi
  done
}
if [[ $mode == new-* ]]; then
  [[ ! -e $file && ! -L $file && ! -L $link && ! -e $link ]] || exit 1
  available "$domain"
  if [[ $mode == new-php ]]; then test -S "/run/php/php$version-fpm.sock"; fi
  if [[ $mode != new-proxy ]]; then
    test "$(id -u "$owner")" -gt 0
    mkdir -m 755 -- "$root"
    made_root=1
    mkdir -m 755 -- "$root/public"
    chown -- "$owner" "$root/public"
  fi
  (set -C; echo "# BluShell $domain" > "$file")
  created=1
  chmod 644 "$file"
  if [[ $engine == nginx ]]; then
    {
      echo 'server {'
      echo '  listen 80;'
      echo "  server_name $domain;"
      echo "  access_log /var/log/nginx/blu-$domain.access.log;"
      echo "  error_log /var/log/nginx/blu-$domain.error.log;"
      echo '  location ~ /\.(?!well-known/) { deny all; }'
      if [[ $mode == new-proxy ]]; then
        echo '  location / {'
        echo "    proxy_pass http://127.0.0.1:$port;"
        echo '    proxy_set_header Host $host;'
        echo '    proxy_set_header X-Forwarded-Proto $scheme;'
        echo '    proxy_set_header X-Forwarded-For $remote_addr;'
        echo '  }'
      else
        echo "  root $root/public;"
        echo '  index index.html index.php;'
        if [[ $mode == new-php ]]; then
          echo '  location ~ \.php$ {'
          echo '    include snippets/fastcgi-php.conf;'
          echo "    fastcgi_pass unix:/run/php/php$version-fpm.sock;"
          echo '  }'
        else
          echo '  location ~* \.php { deny all; }'
        fi
      fi
      echo '}'
    } >>"$file"
  else
    {
      echo '<VirtualHost *:80>'
      echo "  ServerName $domain"
      echo "  CustomLog /var/log/apache2/blu-$domain.access.log combined"
      echo "  ErrorLog /var/log/apache2/blu-$domain.error.log"
      if [[ $mode == new-proxy ]]; then
        echo '  ProxyPreserveHost On'
        echo "  ProxyPass / http://127.0.0.1:$port/"
        echo "  ProxyPassReverse / http://127.0.0.1:$port/"
      else
        echo "  DocumentRoot $root/public"
        echo "  <Directory $root/public>"
        echo '    Options -Indexes'
        echo '    AllowOverride None'
        echo '    Require all granted'
        echo '  </Directory>'
        echo '  <FilesMatch "(?i)\.php$">'
        if [[ $mode == new-php ]]; then
          apache2ctl -M | grep -w proxy_fcgi_module >/dev/null
          echo "    SetHandler \"proxy:unix:/run/php/php$version-fpm.sock|fcgi://localhost/\""
        else
          echo '    Require all denied'
        fi
        echo '  </FilesMatch>'
      fi
      echo '</VirtualHost>'
    } >>"$file"
  fi
else
  test -f "$file"
  test ! -L "$file"
  # Sites made before 0.22 carry the app's old name, BluPanel Desktop.
  first=$(head -n 1 "$file")
  test "$first" = "# BluShell $domain" || test "$first" = "# BluPanel Desktop $domain"
fi
case "$mode" in
  site-off)
    test "$(readlink "$link")" = "$file"
    unlink "$link"
    unlinked=1 ;;
  site-alias|site-port|site-php)
    if [[ $mode == site-alias ]]; then available "$alias"; fi
    test "$(readlink "$link")" = "$file"
    tmp=$(mktemp "$dir/sites-available/.blu.XXXXXXXX")
    cp -p -- "$file" "$tmp"
    old=$tmp
    if [[ $mode == site-port ]]; then
      grep -Eq '^[[:space:]]*(proxy_pass|ProxyPass) .*http://127[.]0[.]0[.]1:[0-9]+' "$file"
      sed -i -E "/^[[:space:]]*(proxy_pass|ProxyPass|ProxyPassReverse) /s@http://127[.]0[.]0[.]1:[0-9]+@http://127.0.0.1:$port@" "$file"
    elif [[ $mode == site-php ]]; then
      test -S "/run/php/php$version-fpm.sock"
      grep -Eq '^[[:space:]]*(fastcgi_pass|SetHandler) .*/run/php/php[0-9.]+-fpm[.]sock' "$file"
      sed -i -E "/^[[:space:]]*(fastcgi_pass|SetHandler) /s@/run/php/php[0-9.]+-fpm[.]sock@/run/php/php$version-fpm.sock@" "$file"
    elif [[ $engine == nginx ]]; then
      grep -Eq '^[[:space:]]*server_name .*;' "$file"
      sed -i -E "/^[[:space:]]*server_name /s/;/ $alias;/" "$file"
    else
      grep -Eq '^[[:space:]]*ServerName ' "$file"
      sed -i "/^[[:space:]]*ServerName /a\\  ServerAlias $alias" "$file"
    fi ;;
  *)
    if [[ $mode == site-on ]]; then available "$domain"; fi
    [[ ! -e $link && ! -L $link ]] || exit 1
    ln -s "$file" "$link"
    linked=1 ;;
esac
check
systemctl reload "$engine"
trap - EXIT
if [[ -n $old ]]; then rm -f -- "$old"; fi
echo "$mode $domain OK"
