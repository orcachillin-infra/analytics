// Package beacon holds the client-side pageview script that caddy injects
// into html responses. It is the single source of truth: cmd/gen-snippet
// renders caddy/analytics.caddy from Script.
package beacon

const Endpoint = "/__analytics/collect"

// Script is a single-line IIFE. It must not contain a backtick or a
// "</script>" sequence, or the generated Caddyfile snippet breaks.
const Script = `<script>(function(){if(navigator.doNotTrack==="1"||navigator.doNotTrack==="yes")return;var p={url:location.href,referrer:document.referrer,ts:Date.now(),viewport:[window.innerWidth,window.innerHeight],screen:[window.screen.width,window.screen.height],lang:navigator.language};var b=JSON.stringify(p);if(navigator.sendBeacon){navigator.sendBeacon("/__analytics/collect",b)}else if(window.fetch){fetch("/__analytics/collect",{method:"POST",body:b,keepalive:true,cache:"no-store"})}})();</script>`

// Replacement is what the replace directive puts in place of </body>.
const Replacement = Script + `</body>`
