#!/bin/sh
# A hook of certbot. install.sh of Cards puts this file into
# /etc/letsencrypt/renewal-hooks/deploy/, where certbot runs everything after a
# certificate of the host is renewed. nginx goes on with the certificate it
# started with until it is asked to read the files again.
systemctl reload nginx
