# BiglyBT has no official container, so the lab builds one from its official release and official remote plugin.
FROM eclipse-temurin:21-jre
RUN apt-get update -q && apt-get install -yq unzip curl >/dev/null
RUN curl -fsSL -o /b.tgz https://github.com/BiglySoftware/BiglyBT/releases/download/v4.2.0.0/GitHub_BiglyBT_unix.tar.gz \
 && echo "908f7a66523f05672a4507ca3dda20f26e8036afe57b6fda428681c4c75f181a  /b.tgz" | sha256sum -c && tar xzf /b.tgz -C /opt && rm /b.tgz \
 && curl -fsSL -o /xm.zip https://files.biglybt.com/plugins/xmwebui_1.3.3.biglybt && unzip -l /xm.zip | head -20 && ls -R /opt | head -60
COPY run.sh /run.sh
CMD ["sh", "/run.sh"]
