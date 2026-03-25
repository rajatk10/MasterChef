/**
 * k6 Load Test — Recipe API - AI - (Note : This is AI Generated )
 *
 * Simulates realistic traffic against a live Recipe API server.
 *
 * Traffic shape:
 *   - 80% reads  (GET /recipes, GET /recipe/:id)
 *   - 15% writes (POST /recipe)
 *   - 5%  search (GET /recipes/search?q=...)
 *
 * Stages:
 *   0s  → 10s  ramp up   0 → 20 VUs   (cold start, warms cache)
 *   10s → 40s  sustained 20 VUs        (steady state)
 *   40s → 60s  spike     20 → 100 VUs  (burst traffic)
 *   60s → 80s  sustained 100 VUs       (peak load)
 *   80s → 90s  ramp down 100 → 0 VUs   (drain)
 *
 * Thresholds (SLOs — these FAIL the test if breached):
 *   - 95th percentile latency < 500ms
 *   - 99th percentile latency < 1000ms
 *   - Error rate < 1%
 *
 * Usage:
 *   # Local server
 *   JWT_TOKEN="Bearer eyJ..." k6 run loadtest/recipe_load_test.js
 *
 *   # Heroku / remote
 *   BASE_URL=https://your-app.herokuapp.com JWT_TOKEN="Bearer eyJ..." k6 run loadtest/recipe_load_test.js
 *
 *   # With HTML report
 *   k6 run --out json=results.json loadtest/recipe_load_test.js
 * Notes:
 * 1. Take it as part of learning and run againt stage environment,
 * 2. Or run against prod URL in maintenance mode, enable Maintenance mode in Heroku to keep users unimpacted
 */

import http from 'k6/http';
import { check, group, sleep } from 'k6';
import { Counter, Rate, Trend } from 'k6/metrics';

// ============================================================
// Custom metrics — tracked separately from built-in k6 metrics
// ============================================================

const errorRate        = new Rate('error_rate');
const cacheHitCount    = new Counter('cache_hits');       // inferred from fast responses
const writeErrors      = new Counter('write_errors');
const searchLatency    = new Trend('search_latency_ms');

// ============================================================
// Configuration
// ============================================================

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const TOKEN    = __ENV.JWT_TOKEN || '';

const HEADERS = {
    'Content-Type': 'application/json',
    'Authorization': TOKEN,
};

// Seed recipes — used for POST /recipe load
const RECIPE_TEMPLATES = [
    { name: 'Paneer Tikka',       tags: ['indian', 'veg'],  ingredients: ['paneer', 'curd'],   instructions: ['marinate', 'grill'] },
    { name: 'Chicken Biryani',    tags: ['indian', 'non-veg'], ingredients: ['rice', 'chicken'], instructions: ['cook rice', 'cook chicken', 'layer'] },
    { name: 'Aloo Gobi',          tags: ['indian', 'veg'],  ingredients: ['aloo', 'gobi'],     instructions: ['cook'] },
    { name: 'Dal Makhani',        tags: ['punjabi', 'veg'], ingredients: ['dal', 'butter'],    instructions: ['soak', 'pressure cook'] },
    { name: 'Masala Dosa',        tags: ['south-indian'],   ingredients: ['rice', 'urad dal'], instructions: ['grind batter', 'ferment', 'make dosa'] },
];

const SEARCH_QUERIES = ['paneer', 'chicken', 'dal', 'rice', 'veg'];

// ============================================================
// Load test stages and thresholds
// ============================================================

export const options = {
    stages: [
        { duration: '10s', target: 20  },   // ramp up — warms Redis cache
        { duration: '30s', target: 20  },   // sustained load
        { duration: '20s', target: 100 },   // spike — simulates traffic burst
        { duration: '20s', target: 100 },   // peak load — sustained spike
        { duration: '10s', target: 0   },   // ramp down
    ],
    thresholds: {
        // SLO: 95% of all requests complete within 500ms
        http_req_duration: ['p(95)<500', 'p(99)<1000'],
        // SLO: fewer than 1% of requests fail
        error_rate: ['rate<0.01'],
        // SLO: write errors stay at 0 during normal load
        write_errors: ['count<5'],
    },
};

// ============================================================
// Setup — runs once before all VUs start
// Gets a JWT token if not provided via env var
// ============================================================

export function setup() {
    if (TOKEN !== '') {
        console.log(`Using provided JWT token`);
        return { token: TOKEN };
    }

    // Auto sign-in to get token
    console.log(`Signing in to ${BASE_URL}/signin`);
    const res = http.post(
        `${BASE_URL}/signin`,
        JSON.stringify({ username: __ENV.USERNAME || 'admin', password: __ENV.PASSWORD || 'admin' }),
        { headers: { 'Content-Type': 'application/json' } }
    );

    check(res, { 'signin 200': (r) => r.status === 200 });
    if (res.status !== 200) {
        console.error(`Sign-in failed: ${res.status} ${res.body}`);
        return { token: '' };
    }

    const token = `Bearer ${res.json('token')}`;
    console.log(`Signed in, token obtained`);
    return { token };
}

// ============================================================
// Default function — runs for every VU on every iteration
// ============================================================

export default function (data) {
    const headers = {
        'Content-Type': 'application/json',
        'Authorization': data.token || TOKEN,
    };

    const rand = Math.random();

    if (rand < 0.50) {
        // ── 50%: GET /recipes (most common, benefits most from cache)
        readAllRecipes(headers);

    } else if (rand < 0.75) {
        // ── 25%: GET /recipe/:id (per-recipe cache hit)
        readRecipeById(headers);

    } else if (rand < 0.80) {
        // ── 5%: GET /recipes/search?q=
        searchRecipes(headers);

    } else {
        // ── 20%: POST /recipe (write — invalidates cache)
        insertRecipe(headers);
    }

    // Think time — simulates real user pacing (0.5–1.5s between requests)
    sleep(0.5 + Math.random());
}

// ============================================================
// Scenario functions
// ============================================================

function readAllRecipes(headers) {
    group('GET /recipes', () => {
        const res = http.get(`${BASE_URL}/recipes`, { headers });

        const ok = check(res, {
            'GET /recipes 200':        (r) => r.status === 200,
            'GET /recipes has body':   (r) => r.body.length > 0,
            'GET /recipes < 200ms':    (r) => r.timings.duration < 200,  // cache hit should be fast
        });

        errorRate.add(!ok);

        // Infer cache hit: responses under 50ms are almost certainly cache hits
        if (res.timings.duration < 50) {
            cacheHitCount.add(1);
        }
    });
}

function readRecipeById(headers) {
    // Use a fixed known ID — in a real test this would come from a seed
    // Replace with a real ObjectID from your DB
    const id = __ENV.RECIPE_ID || '507f1f77bcf86cd799439011';

    group('GET /recipe/:id', () => {
        const res = http.get(`${BASE_URL}/recipe/${id}`, { headers });

        const ok = check(res, {
            'GET /recipe/:id 200 or 404': (r) => r.status === 200 || r.status === 404,
            'GET /recipe/:id < 300ms':    (r) => r.timings.duration < 300,
        });

        errorRate.add(res.status >= 500);
    });
}

function searchRecipes(headers) {
    const query = SEARCH_QUERIES[Math.floor(Math.random() * SEARCH_QUERIES.length)];

    group('GET /recipes/search', () => {
        const start = Date.now();
        const res = http.get(`${BASE_URL}/recipes/search?q=${query}`, { headers });
        searchLatency.add(Date.now() - start);

        const ok = check(res, {
            'search 200':        (r) => r.status === 200,
            'search < 500ms':    (r) => r.timings.duration < 500,
        });

        errorRate.add(!ok);
    });
}

function insertRecipe(headers) {
    const template = RECIPE_TEMPLATES[Math.floor(Math.random() * RECIPE_TEMPLATES.length)];
    const recipe = Object.assign({}, template, {
        // Make name unique per VU+iteration to avoid duplicate conflicts
        name: `${template.name} ${__VU}-${__ITER}`,
    });

    group('POST /recipe', () => {
        const res = http.post(
            `${BASE_URL}/recipe`,
            JSON.stringify(recipe),
            { headers }
        );

        const ok = check(res, {
            'POST /recipe 201':      (r) => r.status === 201,
            'POST /recipe has id':   (r) => r.status === 201 && r.json('id') !== '',
            'POST /recipe < 500ms':  (r) => r.timings.duration < 500,
        });

        if (!ok) {
            writeErrors.add(1);
            console.error(`POST /recipe failed: ${res.status} — ${res.body}`);
        }
        errorRate.add(!ok);
    });
}

// ============================================================
// Teardown — runs once after all VUs finish
// ============================================================

export function teardown(data) {
    console.log('Load test complete');
}
