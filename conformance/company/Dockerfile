# Where the people of a company have their password: OpenLDAP, or a domain of Active Directory,
# which is Samba here. See company.sh.
FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      slapd ldap-utils \
      samba-ad-dc samba-ad-provision samba-dsdb-modules samba-vfs-modules winbind \
      openssl \
 && rm -rf /var/lib/apt/lists/*

COPY company.sh *.ldif /company/
ENTRYPOINT ["bash", "/company/company.sh"]
