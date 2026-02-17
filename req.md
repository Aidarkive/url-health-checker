

The Pre-Flight: Syntax & Parsing
  1.Strict RFC Compliance
  cheme Enforcement
  protocol : "https" - healthy : "http" "degraded", any : "unhealthy "

  DNS & Reachability
  Dual-Stack Support (IPv4 & IPv6)
  IPV4 && IPV6 " healthy 
  IPV4 && !IPV6 : "degraded"
  !IPV4 && !IPV6 : "unheahly 

  Latency: 
  < 200ms : healhy 
  > 200ms : "unhealhy 

  Security Handshake

  Certificate Validity
  Common Name (CN) or SAN == host 

  Protocol Version = TLS 1.2 or 1.3
  > SSLv3, TLS 1.0: unheahyly 

  The HTTP Transaction

  Status Code Logic:
  2xx : Healhy 
  4xx: Unhealthy
  5xx: Unhealthy

  Header Inspection

  Content-Type
  return exact expected type 
  Content-Length:
  headers and connection size must be the same 

  Time to First Byte (TTFB):
  Measure the time from the request being sent to the first byte received. High TTFB indicates backend processing issues

  Total Duratioon : 10s

  Soft 404 Detection

  User-Agent Sensitivity



Status,200 OK,"4xx, 5xx, or 0 (Connection Refused)"
SSL,"Valid, Trusted, TLS 1.2+","Expired, Wrong Host, Self-Signed"
Latency,TTFB < 500ms,TTFB > 2000ms
Redirects,< 3 Hops,Loop detected or > 5 Hops
DNS,Resolves IPv4/IPv6,NXDOMAIN


git remote add origin git@github-ego:/Aidarkive/url-health-checker.git