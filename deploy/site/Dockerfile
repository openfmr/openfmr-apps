# The website and the rules it is served with. Built from the repo's root.
FROM nginxinc/nginx-unprivileged:1.29-alpine
COPY deploy/site/nginx.conf /etc/nginx/conf.d/default.conf
COPY --chmod=755 website /site
