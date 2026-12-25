# A made-up shared server for lab/ways.py: a user without admin rights, and every web server, none of them started.
FROM debian:stable-slim
RUN apt-get update -q && apt-get install -qy --no-install-recommends nginx-light apache2 caddy curl ca-certificates openssl procps cron python3 hostname >/dev/null && rm -rf /var/lib/apt/lists/*
RUN useradd -m -s /bin/bash me && chmod 755 /home/me && a2enmod -q ssl rewrite proxy proxy_http userdir >/dev/null
RUN cd /etc/ssl && openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -subj "/CN=Lab CA" -keyout ca.key -out /usr/local/share/ca-certificates/lab.crt 2>/dev/null && update-ca-certificates >/dev/null \
 && openssl req -newkey rsa:2048 -nodes -subj "/CN=box.example.test" -keyout box.key -out box.csr 2>/dev/null \
 && printf 'subjectAltName=DNS:box.example.test,DNS:*.box.example.test' > ext && openssl x509 -req -in box.csr -CA /usr/local/share/ca-certificates/lab.crt -CAkey ca.key -CAcreateserial -days 3650 -extfile ext -out box.crt 2>/dev/null && chmod 644 box.key
CMD ["sleep", "infinity"]
