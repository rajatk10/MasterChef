# Deployment Containerise APP — Docker & Docker Compose (local Development)

---

## 1. Key Concepts

**Multi-stage builds** — builder stage compiles, runner stage has only the artifact. Keeps images small and clean.

**Build-time vs Runtime env vars:**
- Build-time (`ARG` → `ENV` → `RUN build`) — baked into the artifact. Used for React `REACT_APP_*`.
- Runtime (`-e` / docker-compose `environment:`) — injected when container starts. Used for DB URIs, secrets, ports.

**Service name = hostname** — on a shared Docker network, containers resolve each other by service name. `mongodb:27017`, `redis:6379`, `elasticsearch:9200` — not `localhost`.

**`.dockerignore`** — prevents bloat in build context. Always exclude `node_modules/`, pre-built binaries, `.env`, logs, `.git/`.

**Layer caching** — copy dependency files (`go.mod`, `package.json`) before source. Docker reuses cached layers if deps haven't changed.

---

## 2. Dockerfile Patterns

### Go API
```dockerfile
FROM golang:1.26-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o framework-api .

FROM alpine:3.20
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/framework-api ./framework-api
COPY --from=builder /app/static ./static
EXPOSE 8088
CMD ["./framework-api"]
```
- `CGO_ENABLED=0` — static binary, no C deps
- `ca-certificates` — needed for TLS (Redis, ES)
- Copy `static/` if Gin serves HTML templates at runtime

### React Web
```dockerfile
FROM node:24-alpine AS builder
WORKDIR /app
COPY package-lock.json package.json ./
RUN npm ci
COPY . .
ARG REACT_APP_API_BASE_URL
ENV REACT_APP_API_BASE_URL=$REACT_APP_API_BASE_URL
RUN npm run build

FROM node:24-alpine
WORKDIR /app
RUN npm install -g serve
COPY --from=builder /app/build ./build
EXPOSE 3000
ENV PORT=3000
CMD ["serve", "-s", "build"]
```
- `ARG` → `ENV` → `RUN npm run build` — order matters, CRA bakes env vars at build time
- `serve -s` — SPA mode, all routes redirect to `index.html`
- `ENV PORT=3000` is default; overridden at runtime on Heroku/EKS/GKE

---

## 3. Docker Compose

### Start everything
```bash
docker-compose up -d
```

### Build and start specific service
```bash
docker-compose up -d --build recipe-api
```

### Restart without rebuild
```bash
docker-compose restart recipe-api
```

### Tear down and recreate one service
```bash
docker-compose rm -sf recipe-api
docker-compose up -d recipe-api
```

### Scale a service
```bash
docker-compose up -d --scale recipe-api=3
```

---

## 4. Building Images Manually

```bash
# Go API
docker build -t recipe-api:v1 .

# React web (build arg required to bake API URL)
docker build --build-arg REACT_APP_API_BASE_URL=http://localhost:8088 -t recipes-web:v1 ./recipes-web
```

---

## 5. Running Containers

```bash
# With env vars
docker run -d -p 8088:8088 \
  -e MONGODB_URI="mongodb://admin:pass123@host:27017/recipeDB?authSource=admin" \
  -e REDIS_ADDR="redis:6379" \
  -e ELASTICSEARCH_URI="http://es:9200" \
  -e JWT_SECRET="secret" \
  recipe-api:v1

# Shell access (alpine uses sh not bash)
docker run -it --rm recipe-api:v1 /bin/sh

# Check files inside image
docker run --rm recipe-api:v1 ls -la /app/
```

---

## 6. Troubleshooting Commands

Now docker desktop is has all options to view logs, inspect containers, run commands via Exec. Use it. 
```bash
# View logs
docker logs <container_name>
docker-compose logs recipe-api
docker-compose logs -f recipe-api          # follow/tail

# Inspect env vars injected into container
docker inspect <container_name> --format '{{json .Config.Env}}'

# Check if value is baked into React bundle
docker run --rm recipes-web:v1 grep -r "localhost:8088" /app/build/static/js/

# Check shell env (may override .env)
echo $MONGODB_URI

# Unset shell overrides so .env takes effect
unset MONGODB_URI REDIS_ADDR REDIS_PASS ELASTICSEARCH_URI JWT_SECRET

# Check running containers
docker ps
docker-compose ps

# Check image sizes
docker images

# Check which network a container is on
docker inspect <container_name> --format '{{json .NetworkSettings.Networks}}'

# Exec into running container
docker exec -it <container_name> /bin/sh
```

---

## 7. Scaling with nginx (Local / docker-compose)
- Refer nginx [begineer](https://nginx.org/en/docs/beginners_guide.html) guide to understand worker & master processes within nginx.
### Why nginx is needed for scaling
Without nginx, `--scale recipe-api=3` starts 3 containers but only one can bind to host port `8088` — the others are unreachable. nginx sits in front and distributes traffic across all instances.

```
Client → nginx:8081 → recipe-api instance 1
                    → recipe-api instance 2
                    → recipe-api instance 3
```

Docker DNS automatically round-robins when the upstream uses the service name (`recipe-api`).

### Rules for a scalable service in docker-compose
- No `container_name` — Docker needs to auto-generate unique names per instance
- No fixed host port (`"8088:8088"`) — use internal-only (`"8088"`)
- nginx handles the single external entry point

### Scale commands
```bash
# Scale API to 3 instances
docker-compose up -d --scale recipe-api=3

# Scale web to 2 instances
docker-compose up -d --scale recipe-web=2

# Verify instances running
docker-compose ps

# Watch nginx routing — upstream= shows which instance handled the request
docker-compose logs -f nginx
```

### nginx config for scaling
```nginx
upstream recipe-api {
    server recipe-api:8088;   # Docker DNS resolves to all instances
}
server {
    listen 80;
    access_log /dev/stdout upstream_log;   # stdout so docker logs captures it
    location / {
        proxy_pass http://recipe-api;
    }
}
```

### nginx log format to see upstream instance
```nginx
log_format upstream_log '$remote_addr - [$time_local] "$request" '
                        'status=$status upstream=$upstream_addr '
                        'response_time=$upstream_response_time';
```
`$upstream_addr` shows the container IP that handled each request — confirms round-robin is working.

### Other nginx capabilities to learn
- **SSL termination** — nginx handles HTTPS, app stays plain HTTP internally (`ssl_certificate`, `ssl_certificate_key`)
- **Rate limiting** — throttle requests per IP (`limit_req_zone`, `limit_req`)
- **Caching** — cache upstream responses, reduce API load (`proxy_cache_path`, `proxy_cache`)
- **Health checks** — remove unhealthy upstreams automatically (`upstream` + `max_fails`, `fail_timeout`)
- **Gzip compression** — compress responses (`gzip on`, `gzip_types`)
- **Request buffering** — protect slow upstream from fast clients

---

## 8. Scaling for Production (EKS / GKE)

The same images work on Kubernetes — just set env vars in the pod spec:

```yaml
env:
  - name: MONGODB_URI
    valueFrom:
      secretKeyRef:
        name: recipe-secrets
        key: mongodb-uri
```

- **API is stateless** — safe to run N replicas, all share Mongo/Redis/ES
- **Web is static files** — trivially scalable
- For deploying API and web on Kubernetes, refer to [Kubernetes Deployment](https://kubernetes.io/docs/concepts/workloads/controllers/deployment/)
- **Managed services** — replace Docker containers with Atlas (Mongo), ElastiCache (Redis), Elastic Cloud (ES) in production

---

## 8. Gotchas

| Issue | Cause | Fix |
|---|---|---|
| Shell env var overrides `.env` | `docker-compose` substitutes shell vars over `.env` | `unset VAR` before running compose |
| Container can't reach other service | Different networks or wrong hostname | Use service name as hostname, ensure same network |
| TLS error on plain Redis | Code applied TLS when address wasn't `localhost` | Apply TLS only when `REDIS_PASS` is non-empty |
| `serve -l 3000` fails | `-l` flag expects `tcp:PORT` in serve v14+ | Use `ENV PORT=3000` + `CMD ["serve", "-s", "build"]` |
| React blank page | Unhandled error response, `.map()` on non-array | Check `res.ok` before `.json()`, guard with `Array.isArray()` |
| Gin panics: `pattern matches no files` | `static/` not copied in final Docker stage | Add `COPY --from=builder /app/static ./static` |
| `engine.Use()` applies to all routes | Gin global middleware chain affects all routes | Use `engine.Group()` to scope middleware to specific routes |
