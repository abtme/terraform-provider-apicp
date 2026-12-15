resource "apicp_web_domain" "example" {
  domain = "example.com"
}

# One vhost can answer to several names. Each alias serves the same files as the domain and is
# covered by the same certificate; every name must resolve to the node.
resource "apicp_web_domain" "with_www" {
  domain  = "example.org"
  aliases = ["www.example.org"]
}

resource "apicp_tls_certificate" "with_www" {
  vhost_id = apicp_web_domain.with_www.id
}

# The same, but www.example.info only redirects to https://example.info (apicp 0.15.0+), so the
# site has one address. The certificate still covers both names.
resource "apicp_web_domain" "www_redirects" {
  domain           = "example.info"
  aliases          = ["www.example.info"]
  redirect_aliases = true
}

resource "apicp_tls_certificate" "www_redirects" {
  vhost_id = apicp_web_domain.www_redirects.id
}

# A Node.js app instead of static files or PHP: deploy it into /home/<unix_user>/app over SSH
# (see apicp_ssh_access), build it, then touch ~/app/restart.txt. EmDash and other Astro sites
# work with the default start file, dist/server/entry.mjs.
resource "apicp_web_domain" "node_app" {
  domain       = "app.example.net"
  node_version = "24"
}
