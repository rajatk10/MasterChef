# Heroku Deployment Guide (React + Gin + Add-ons + Nginx)

This guide documents the deployment path for your current setup:
- Frontend: `recipes-web` (React)
- Backend: `framework-api` (Gin)
- Add-ons: Bonsai (Elasticsearch), ObjectRocket MongoDB, Heroku Redis

---

## 1) Recommended Deployment Topology

Use **two Heroku apps**:
1. `cookapi` (Gin backend APIs)
2. `recipes-react-web` (React frontend)

Reason:
- independent deploy/rollback
- simpler scaling
- cleaner logs
- easy CORS configuration

---

## 2) Frontend (React) Deployment to Heroku

### 2.1 Prepare frontend scripts
In `recipes-web/package.json`, use production-serving start script:

```json
{
  "scripts": {
    "build": "react-scripts build",
    "start": "serve -s build -l $PORT"
  }
}
```

If needed:
```bash
cd recipes-web
npm i serve
```

Optional `Procfile` in `recipes-web`:
```txt
web: npm start
```

### 2.2 Create frontend app
```bash
cd recipes-web
heroku create recipes-react-web
```

### 2.3 Set frontend env vars
Set backend URL used by React:
```bash
heroku config:set REACT_APP_API_BASE_URL=https://cookapi.herokuapp.com -a recipes-react-web
```

> For CRA apps, `REACT_APP_*` vars are build-time values. Redeploy after changing them.

### 2.4 Deploy frontend from monorepo
From repo root (`framework-api`):
```bash
git subtree push --prefix recipes-web heroku-react main
```

Set dedicated remote first (recommended):
```bash
heroku git:remote -a recipes-react-web -r heroku-react
```

### 2.5 Verify
- Open frontend app URL
- Confirm network calls target `https://cookapi.herokuapp.com/...`

---

## 3) Backend (Gin) Deployment to Heroku

### 3.1 Use dynamic Heroku port
In `main.go`, run server on `PORT` env with fallback for local:

```go
port := os.Getenv("PORT")
if port == "" {
    port = "8088"
}
engine.Run(":" + port)
```

### 3.2 CORS allow frontend domain
Add your deployed React domain in CORS allowlist:
- `https://recipes-react-web-....herokuapp.com`
- local dev origins as needed

### 3.3 Create backend app
```bash
heroku create cookapi
```

### 3.4 Deploy backend
```bash
git push heroku main
```

### 3.5 Set backend config vars
```bash
heroku config:set MONGODB_URI=... -a cookapi
heroku config:set REDIS_URL=... -a cookapi
heroku config:set ELASTICSEARCH_URI=... -a cookapi
heroku config:set JWT_SECRET=... -a cookapi
```

---

## 4) Add-ons Setup (Backend app: `cookapi`)

## 4.1 Bonsai Elasticsearch
Provision:
```bash
heroku addons:create bonsai:<plan> -a cookapi
```

Get addon config var (commonly `BONSAI_URL`):
```bash
heroku config -a cookapi
```

Map to app env expected by code:
```bash
heroku config:set ELASTICSEARCH_URI="$(heroku config:get BONSAI_URL -a cookapi)" -a cookapi
```

Notes:
- Use provider URL exactly as provided.
- If URL includes auth, client should parse/use it.

## 4.2 MongoDB (ObjectRocket)
Provision:
```bash
heroku addons:create objectrocket:<plan> -a cookapi
```

Check config var name in app config (often URI-style var). Then map to:
```bash
heroku config:set MONGODB_URI=<objectrocket_mongo_uri> -a cookapi
```

## 4.3 Heroku Redis
Provision:
```bash
heroku addons:create heroku-redis:<plan> -a cookapi
```

Map provider var to your code var if needed:
```bash
heroku config:set REDIS_URL="$(heroku config:get REDIS_TLS_URL -a cookapi)" -a cookapi
```
or use whichever Redis URL var your add-on provides.

TLS note:
- For `rediss://` URLs, enable TLS config in Go redis client.
- Keep verification on when cert chain is trusted by provider/runtime.

---

## 5) Runtime Verification Checklist

Backend app:
```bash
heroku logs --tail -a cookapi
```

Frontend app:
```bash
heroku logs --tail -a recipes-react-web
```

API checks:
- `GET /recipes`
- `GET /recipes/search?q=paneer`
- `POST /signin`

Cross-app check:
- Open frontend, verify API calls and no CORS errors.

---

## 6) Rollback / Wrong-App Deploy Safety

Always scope commands with app name:
```bash
heroku releases -a cookapi
heroku rollback v<prev> -a cookapi
```

Use separate remotes to avoid accidental deploys:
- `heroku-api` -> `cookapi`
- `heroku-react` -> `recipes-react-web`

---

## 7) Nginx for Web/API Traffic Segregation

### Important Heroku note
Heroku router does not let one app directly act as Nginx reverse proxy for another app by path in the same dyno model.

Recommended Heroku-friendly segregation:
- Frontend at `app.example.com` (React app)
- Backend at `api.example.com` (Gin app)
- Use DNS + CORS

### If you still want Nginx path-based routing (`/api` vs `/`)
Run Nginx outside Heroku (VM/Kubernetes/edge proxy), then route:
- `/` -> frontend app URL
- `/api/` -> backend app URL

Example Nginx sketch:
```nginx
server {
    listen 443 ssl;
    server_name example.com;

    location /api/ {
        proxy_pass https://cookapi.herokuapp.com/;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location / {
        proxy_pass https://recipes-react-web.herokuapp.com/;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

---

## 8) Local vs Heroku Env Mapping

Local:
- `REACT_APP_API_BASE_URL=http://localhost:8088`
- `MONGODB_URI=mongodb://localhost:27017`
- `REDIS_URL=redis://localhost:6379/0`
- `ELASTICSEARCH_URI=http://localhost:9200`

Heroku:
- `REACT_APP_API_BASE_URL=https://<cookapi>.herokuapp.com`
- `MONGODB_URI=<objectrocket_uri>`
- `REDIS_URL=<heroku_redis_url>`
- `ELASTICSEARCH_URI=<bonsai_url>`

---

## 9) Fast Troubleshooting

- `403` on API from frontend: CORS origin missing.
- `lookup elasticsearch: no such host`: using Docker hostname from non-Docker runtime; use proper URI.
- React still calling old API URL: rebuild/redeploy frontend (`REACT_APP_*` is build-time).
- Redis EOF on Heroku: validate `REDIS_URL`, `rediss` TLS handling, and connection/pool timeouts.

---

This is the baseline deploy process. Once stable, next step is adding a worker dyno for async indexing/events.
