export HOME=/config
mkdir -p /config/.biglybt/plugins && cd /config/.biglybt/plugins && [ -d xmwebui ] || unzip -qo /xm.zip -d /config/.biglybt/plugins/xmwebui
cd /config
(sleep 8; echo 'set "Plugin.xmwebui.Password Enable" true boolean'; echo 'set Plugin.xmwebui.User lab string'; echo 'set Plugin.xmwebui.Password lab-password-1 password'; exec sleep infinity) |
exec java -Duser.home=/config -Djava.awt.headless=true -cp "$(find /opt -name '*.jar' | tr '\n' ':')" com.biglybt.ui.Main --ui=console
