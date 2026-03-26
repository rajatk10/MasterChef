FROM node:24-alpine AS builder
WORKDIR /app
COPY package-lock.json package.json ./
RUN npm ci
COPY . .
ARG REACT_APP_API_BASE_URL
ENV REACT_APP_API_BASE_URL=$REACT_APP_API_BASE_URL
RUN npm run build
#Stage 1 (builder): installs all deps + compiles React → produces build/ folder
#Stage 2 (runner): installs serve + copies build/ folder → serves it
FROM node:24-alpine
WORKDIR /app
RUN npm install -g serve
COPY --from=builder /app/build ./build
EXPOSE 3000
ENV PORT=3000
CMD ["serve", "-s", "build"]