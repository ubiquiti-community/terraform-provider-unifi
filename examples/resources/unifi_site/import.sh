# Import using the site's controller id (the `_id` from
# /proxy/network/api/self/sites): a 24-hex id, or a UUID on UniFi Network 11.
terraform import unifi_site.mysite 5fe6261995fe130013456a36
terraform import unifi_site.mysite 864031f8-6747-498b-9509-7fb704a144a4

# Or import by the site's short name. Any value that is not a controller id is
# treated as a name; use the `name=` prefix to be explicit (e.g. the default
# site is named `default`).
terraform import unifi_site.mysite name=default
