# The proxies that .deploy/proxy has a file for, each with that file where it says that it belongs.
# examples_test.go puts Netboot beside them, as all of the files are for a proxy on the same
# computer:
#
#   docker build --file conformance/proxies/Dockerfile --target nginx .deploy/proxy
#
# Where a file says which commands it takes, those are run, but for the restart.
FROM haproxy:3.5.2@sha256:23953a9b5c6125b6d593d95627e511734ca7007973c894f0a5931bb19a9c1455 AS haproxy
COPY haproxy.cfg /etc/haproxy/
CMD ["haproxy", "-f", "/etc/haproxy/haproxy.cfg"]

FROM nginx:1.31.11@sha256:b7045cf4e8f06ed868be035be6769cf74868104a44c0f137edb65385c9ebbae1 AS nginx
COPY nginx.conf /etc/nginx/conf.d/netboot.conf
RUN sed -n 's/^#   sudo //p' /etc/nginx/conf.d/netboot.conf | sh -ex

# No authority signs for the name of a test, so it is the way with files that is turned on here.
FROM caddy:2.11.9@sha256:ba5419d52b77fc3e52d78418342ed27f009d9d36dbae790d12a5dfbbde1b4ab7 AS caddy
COPY Caddyfile /etc/caddy/
RUN sed -i 's|# tls /etc|tls /etc|' /etc/caddy/Caddyfile

FROM traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09 AS traefik
COPY traefik/traefik.yaml /etc/traefik/
COPY traefik/netboot.yaml /etc/traefik/dynamic/

# The one of Debian, because the file says how to turn it on there.
FROM debian:trixie@sha256:db311a288aef4e4e0a3c2c1de9a948150774c7a16ac449fc117c899faff8902c AS apache
RUN apt-get update && apt-get install -y --no-install-recommends apache2 && rm -r /var/lib/apt/lists
COPY apache.conf /etc/apache2/sites-available/netboot.conf
RUN sed -n '/systemctl/d; s/^#   sudo //p' /etc/apache2/sites-available/netboot.conf | sh -ex
CMD ["apachectl", "-D", "FOREGROUND"]
