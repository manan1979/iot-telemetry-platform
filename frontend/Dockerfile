FROM node:22-alpine AS build

WORKDIR /app

COPY package.json package-lock.json ./
RUN npm ci

COPY . .

# Vite inlines these at build time, so the API origin the browser will call has
# to be known here rather than at container start.
ARG VITE_API_BASE_URL=http://localhost:8080
ARG VITE_DEVICE_ONLINE_THRESHOLD_MS=20000
ARG VITE_MAX_CHART_POINTS=1200
ENV VITE_API_BASE_URL=$VITE_API_BASE_URL \
    VITE_DEVICE_ONLINE_THRESHOLD_MS=$VITE_DEVICE_ONLINE_THRESHOLD_MS \
    VITE_MAX_CHART_POINTS=$VITE_MAX_CHART_POINTS

RUN npm run build

FROM nginxinc/nginx-unprivileged:1.29-alpine

COPY --from=build /app/dist /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf

EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=3 \
    CMD wget --quiet --output-document=/dev/null http://127.0.0.1:8080/ || exit 1
