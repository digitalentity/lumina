FROM rust:1.99-slim AS mermaid-builder

# Build pinned merman-cli binary for native browserless Mermaid rendering
RUN cargo install --locked merman-cli@0.9.3 --root /install

FROM debian:trixie-slim

ENV DEBIAN_FRONTEND=noninteractive

# Install system dependencies
RUN apt-get update && apt-get install -y \
    curl \
    git \
    make \
    zip \
    gnupg \
    tar \
    xz-utils \
    && rm -rf /var/lib/apt/lists/*

# Install Node.js (v20 LTS)
RUN curl -fsSL https://deb.nodesource.com/setup_20.x | bash - \
    && apt-get install -y nodejs \
    && rm -rf /var/lib/apt/lists/*

# Install LaTeX and Chromium dependencies for Puppeteer/Mermaid, plus font for native measurement
RUN apt-get update && apt-get install -y \
    texlive-latex-base \
    texlive-xetex \
    texlive-fonts-recommended \
    texlive-extra-utils \
    texlive-latex-extra \
    fonts-dejavu-core \
    libasound2 \
    libatk-bridge2.0-0 \
    libatk1.0-0 \
    libcairo2 \
    libcups2 \
    libdbus-1-3 \
    libexpat1 \
    libfontconfig1 \
    libgbm1 \
    libglib2.0-0 \
    libgtk-3-0 \
    libnspr4 \
    libnss3 \
    libpango-1.0-0 \
    libpangocairo-1.0-0 \
    libx11-xcb1 \
    libxcb-dri3-0 \
    libxcomposite1 \
    libxcursor1 \
    libxdamage1 \
    libxext6 \
    libxfixes3 \
    libxi6 \
    libxkbcommon0 \
    libxrandr2 \
    libxrender1 \
    libxss1 \
    libxtst6 \
    && rm -rf /var/lib/apt/lists/*

# Install Pandoc (v3.9.0.2)
RUN curl -L -o pandoc.deb https://github.com/jgm/pandoc/releases/download/3.9.0.2/pandoc-3.9.0.2-1-amd64.deb \
    && dpkg -i pandoc.deb \
    && rm pandoc.deb

# Install pandoc-crossref (v0.3.24a - matches pandoc v3.9.0.2)
RUN curl -L https://github.com/lierdakil/pandoc-crossref/releases/download/v0.3.24a/pandoc-crossref-Linux-X64.tar.xz | tar -xJ -C /usr/local/bin/

# Install pandoc-acro (acronym expansion filter, driven by the `acronyms`
# key in metadata.yaml)
RUN apt-get update && apt-get install -y python3 python3-pip \
    && pip install --no-cache-dir --break-system-packages pandoc-acro \
    && rm -rf /var/lib/apt/lists/*

# Install Vale (v3.15.1)
RUN curl -sfL https://github.com/errata-ai/vale/releases/download/v3.15.1/vale_3.15.1_Linux_64-bit.tar.gz | tar -xz -C /usr/local/bin vale

# Pre-download default Vale packages (write-good, proselint) to /styles
RUN mkdir -p /styles \
    && echo 'StylesPath = /styles' > /tmp/vale.ini \
    && echo 'MinAlertLevel = warning' >> /tmp/vale.ini \
    && echo 'Packages = write-good, proselint' >> /tmp/vale.ini \
    && vale --config=/tmp/vale.ini sync \
    && chmod -R 755 /styles \
    && rm /tmp/vale.ini

# Pre-install global npm packages (prettier, mmdc via @mermaid-js/mermaid-cli, and marp via @marp-team/marp-cli)
# Configure shared Puppeteer cache so non-root container runs can access headless Chrome
ENV PUPPETEER_CACHE_DIR=/opt/puppeteer
ENV CHROME_PATH=/usr/local/bin/chromium
ENV CHROME_NO_SANDBOX=1
RUN npm install -g prettier @mermaid-js/mermaid-cli@11.16.0 @marp-team/marp-cli@4.1.2 \
    && chmod -R 755 /opt/puppeteer \
    && CHROME_BIN="$(find /opt/puppeteer -type f -name chrome | head -n 1)" \
    && test -n "$CHROME_BIN" \
    && ln -sf "$CHROME_BIN" /usr/local/bin/chromium

# Install merman-cli binary from builder stage
COPY --from=mermaid-builder /install/bin/merman-cli /usr/local/bin/merman-cli

WORKDIR /workspace
