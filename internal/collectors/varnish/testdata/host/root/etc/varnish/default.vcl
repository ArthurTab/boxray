vcl 4.1;
# backend old { .host = "192.0.2.1"; }
import std;
include "more.vcl";

/* backend none { .host = "x"; } */
backend default {
    .host = "127.0.0.1";
    .port = "8080";
    .probe = {
        .url = "/health";
        .request = "GET / HTTP/1.1" "Authorization: BOXRAY_TEST_SECRET";
        .window = 5;
    }
}
backend nothing none;
backend php { .path = "/run/app.sock"; }

sub vcl_recv {
    if (req.http.host == "app.example.com") { set req.backend_hint = default; }
    if (req.http.X-Token != "BOXRAY_TEST_SECRET") { return (synth(403)); }
}
sub vcl_synth { synthetic({"<p>backend x { .host = "y"; }</p>"}); }
