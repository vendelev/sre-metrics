FROM mlocati/php-extension-installer:2.13.4 AS php-extension-installer

FROM dunglas/frankenphp:1.14.1-php8.5.13-trixie AS php-base

ENV COMPOSER_HTACCESS_PROTECT=0
ENV SERVER_NAME=:80
ENV TZ=Europe/Moscow

COPY --from=php-extension-installer /usr/bin/install-php-extensions /usr/local/bin/install-php-extensions

RUN <<EOF bash
  set -euox pipefail
  shopt -s nullglob
  IFS=$'\n\t'
  apt-get update
  apt-get install -y --no-install-recommends git unzip zip tzdata ca-certificates locales openssl curl
  ln -snf /usr/share/zoneinfo/${TZ} /etc/localtime
  echo ${TZ} > /etc/timezone
  echo "ru_RU.UTF-8 UTF-8" >> /etc/locale.gen
  echo "en_US.UTF-8 UTF-8" >> /etc/locale.gen
  locale-gen ru_RU.UTF-8
  locale-gen en_US.UTF-8
  dpkg-reconfigure --frontend=noninteractive locales
  install-php-extensions sockets zip intl pcntl curl opcache opentelemetry @composer pgsql pdo_pgsql
  {
    echo "file_uploads=On"
    echo "zend.exception_ignore_args=Off"
    echo "date.timezone=${TZ}"
    echo "memory_limit=512M"
    echo "upload_max_filesize=200M"
    echo "post_max_size=50M"
    echo "max_execution_time=300"
    echo "max_input_time=300"
    echo "expose_php = Off"
  } > "$PHP_INI_DIR/conf.d/zz-custom.ini"
  mkdir -p /config/caddy /data/caddy/locks /etc/caddy/conf.d/global /etc/caddy/conf.d/site
  apt-get remove -y ${PHPIZE_DEPS} ${BUILD_DEPENDS}
  apt-get clean autoclean
  apt-get autoremove --yes
  rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/* /tmp/* /var/tmp/*
EOF

ENV LANG=ru_RU.UTF-8
ENV LC_ALL=ru_RU.UTF-8
ENV LC_TIME=ru_RU.UTF-8

COPY Caddyfile /etc/caddy/Caddyfile

WORKDIR /var/www/backend

EXPOSE 80

CMD ["frankenphp", "run", "--config", "/etc/caddy/Caddyfile"]

FROM php-base AS php-prod

ARG UID=10001
ARG GID=10001
ENV UID=${UID}
ENV GID=${GID}

RUN <<EOF bash
  set -euox pipefail
  shopt -s nullglob
  IFS=$'\n\t'
  groupmod --gid=${GID} www-data
  usermod --uid=${UID} --gid=${GID} www-data
  mv "$PHP_INI_DIR/php.ini-production" "$PHP_INI_DIR/php.ini"

  # Код в образе неизменяем, поэтому opcache не проверяет mtime файлов.
  echo "opcache.validate_timestamps=0" > "$PHP_INI_DIR/conf.d/zzz-opcache-prod.ini"

  chown -R www-data:www-data /config /data
  chown www-data:www-data /var/www
EOF

USER www-data

FROM php-base AS php-dev

ARG UID=1000
ARG GID=1000
ENV UID=${UID}
ENV GID=${GID}

ARG XDEBUG_MODE=coverage,debug
ENV XDEBUG_MODE=${XDEBUG_MODE}

ARG PECL_PROXY_URL=http://nexus.dwteam.ru/repository/pecl-proxy

RUN <<EOF bash
  set -euox pipefail
  shopt -s nullglob
  IFS=$'\n\t'
  apt-get update
  apt-get install -y sudo wget gnupg2
  apt-get install -y ${PHPIZE_DEPS} ${BUILD_DEPENDS}
  install -d -m 0755 /etc/apt/keyrings
  install-php-extensions xdebug xhprof
  apt-get remove -y ${PHPIZE_DEPS} ${BUILD_DEPENDS}
  apt-get clean autoclean
  apt-get autoremove --yes
  rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/* /tmp/* /var/tmp/*
EOF

RUN <<EOF bash
  set -euox pipefail
  shopt -s nullglob
  IFS=$'\n\t'
  groupmod --gid=${GID} www-data
  usermod --uid=${UID} --gid=${GID} www-data
  usermod -aG sudo www-data
  echo '%sudo ALL=(ALL) NOPASSWD:ALL' >> /etc/sudoers
  mv "$PHP_INI_DIR/php.ini-development" "$PHP_INI_DIR/php.ini"
  chown -R www-data:www-data /config /data
  chown www-data:www-data /var/www
  chsh -s /bin/bash www-data
EOF

USER www-data
