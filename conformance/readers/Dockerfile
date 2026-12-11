# What the makers of the installers have for looking at an answer file, and what they say of what
# may be in one. See read.py.
FROM quay.io/coreos/ignition-validate:v2.28.0@sha256:3b21a2271b4cfe295bc5fea25f61ab732d0578654863971013fb47a528ca836a AS ignition

FROM python:3.15-slim-trixie@sha256:0f67aa500f18586fe4e9bb124c4431661e28e5254fddab76027fc8b8fc751b8a

SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-get update \
 && apt-get install -y --no-install-recommends curl libarchive-tools libxml2-utils xz-utils \
 && rm -rf /var/lib/apt/lists/*
COPY requirements.txt /
RUN pip install --no-cache-dir --require-hashes -r /requirements.txt
COPY --from=ignition /usr/local/bin/ignition-validate /usr/local/bin/

# What Ubuntu's installer takes, as it comes with 24.04 and with 26.04.
RUN mkdir /ubuntu \
 && curl -fsSL https://raw.githubusercontent.com/canonical/subiquity/d007ed5b04e82663f510ab564afb2bb81906de7e/autoinstall-schema.json -o /ubuntu/24.04 \
 && curl -fsSL https://raw.githubusercontent.com/canonical/subiquity/e3ba1544aea0f861ab28e3dd3952737bf0bd151c/autoinstall-schema.json -o /ubuntu/26.04

# It is a lot of small files that are fetched below, and one of them that does not come at once is
# no reason to give up.
RUN printf 'retry = 5\nretry-all-errors\n' > /root/.curlrc

# YaST looks at a profile with these before it does anything.
RUN curl -fsSL https://download.opensuse.org/distribution/leap/15.6/repo/oss/x86_64/yast2-schema-default-4.6.3-150600.1.2.x86_64.rpm \
  | bsdtar -xf - -C / ./usr/share/YaST2/schema/autoyast

# Debian's installer is made of small packages, and each brings the questions that it can ask.
RUN <<'SCRIPT'
packages='apt-mirror-setup|apt-setup-udeb|base-installer|choose-mirror-bin|clock-setup|di-utils|finish-install|grub-installer|hw-detect'
packages+='|keyboard-configuration|localechooser|netcfg|partman-[a-z0-9-]+|pkgsel|popularity-contest|preseed-common|tasksel|tzsetup-udeb|user-setup-udeb'
for release in bookworm trixie; do
  mkdir -p /debian/$release
  for index in main/debian-installer/binary-amd64 main/binary-amd64; do
    curl -fsSL https://deb.debian.org/debian/dists/$release/$index/Packages.xz | xz -dc \
      | awk '/^Package: / { name = $2 } /^Filename: / { print name, $2 }' | grep -E "^($packages) " > /tmp/found
    while read -r name file; do
      curl -fsSL https://deb.debian.org/debian/$file -o /tmp/package
      dpkg-deb --info /tmp/package templates > /debian/$release/$name 2> /dev/null || rm /debian/$release/$name
    done < /tmp/found
  done
done
rm /tmp/found /tmp/package
SCRIPT

COPY read.py /
ENTRYPOINT ["python3", "-I", "/read.py"]
