#!/usr/bin/env bash
#
# The directory of a company that uses Netboot. What it runs is the first word that this is
# started with:
#
#   openldap   people are under ou=people,dc=example,dc=net, and it encrypts when it is asked to
#   samba      the domain corp.example.net, which encrypts from the beginning
#
# In both, Hana looks after Netboot, Farah uses it, and Gustav works there and may not. All of
# them have the same password, and so has the account that looks people up.
#
# The certificate of either is for 127.0.0.1, and vouches for itself. It is in /company/cert.pem.
set -euo pipefail
umask 077

password='Correct horse 1'

openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=The directory" -addext "subjectAltName=IP:127.0.0.1" \
	-keyout /company/key.pem -out /company/cert.pem 2> /dev/null

openldap() {
	mkdir -p /company/config /company/people /run/slapd
	slapadd -F /company/config -n 0 -l /company/openldap.ldif
	slapd -F /company/config -h "ldapi:/// ldap:///"
	# These go in while it runs, because that is when it works out who is a member of what.
	ldapadd -Q -Y EXTERNAL -H ldapi:/// -f <(sed "s/PASSWORD/$password/" /company/people.ldif) > /dev/null
	echo "The directory is there."
	exec sleep infinity
}

samba() {
	rm -f /etc/samba/smb.conf
	samba-tool domain provision --server-role=dc --realm=CORP.EXAMPLE.NET --domain=CORP --host-name=dc1 \
		--adminpass="$password" --dns-backend=SAMBA_INTERNAL \
		--option='tls certfile=/company/cert.pem' --option='tls keyfile=/company/key.pem' --option='tls cafile=' 2>&1

	samba-tool user create netboot "$password"
	samba-tool user create hana "$password" --given-name=Hana --surname=Sato --mail-address=hana@example.net
	samba-tool user create farah "$password" --given-name=Farah --surname=Nasser --mail-address=farah@example.net
	samba-tool user create gustav "$password" --given-name=Gustav --surname=Lind
	samba-tool group add netboot-admins
	samba-tool group add netboot-operators
	samba-tool group addmembers netboot-admins hana
	samba-tool group addmembers netboot-operators farah

	# And two who know their password and still can't sign in.
	samba-tool user create left "$password"
	samba-tool user disable left
	samba-tool user create new "$password" --must-change-at-next-login
	echo "The directory is there."
	exec /usr/sbin/samba --foreground --no-process-group --debug-stdout
}

"$1"
