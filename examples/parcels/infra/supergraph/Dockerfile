# Composes the parcels supergraph (mesh.config.ts) with GraphQL Mesh's compose CLI, into
# /supergraph/supergraph.graphql, which the gateway loads.
FROM node:22-alpine@sha256:1314fb30ec37592d5845e5a160d522c0e680972aa534549940b8d73bde88481a
WORKDIR /compose
COPY package.json package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY mesh.config.ts ./
CMD ["npx", "mesh-compose", "-o", "/supergraph/supergraph.graphql"]
