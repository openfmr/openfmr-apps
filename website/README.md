# openfmr.com

Plain files: no scripts, no cookies, nothing from other companies. The page is one day at a clinic, and the sky follows the scrolling with CSS alone. Older browsers and people who asked for less motion see a calm morning.

- **Claim only what works.** If the app changes, change the page and its pictures. All people in the pictures are made up.
- [`deploy/site/nginx.conf`](../deploy/site/nginx.conf) has the rules for browsers. They refuse scripts, so don't add any.
- After a change to `style.css`, raise the number behind `style.css?v=` in the three pages.
- After a change to a page, change its date in `sitemap.xml`. `.well-known/security.txt` runs out at the end of 2027.
- The questions are twice in `index.html`: for people, and for search engines in the `ld+json` part.

Look at it with its real rules, and check it (sizes, accessibility, links, rules for browsers):

```sh
docker build -t openfmr-site -f deploy/site/Dockerfile . && docker run --rm -p 127.0.0.1:8172:8080 openfmr-site
node website/check.mjs http://127.0.0.1:8172
```

Put it online after a commit: `deploy/site/deploy.sh SSH-NAME openfmr.com`

The font is Figtree, with its licence in `fonts/OFL.txt`.
