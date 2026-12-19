<?php

declare(strict_types=1);

return [
    'ldapDsn' => env('LDAP_DNS', ''),
    'ldapLogin' => env('LDAP_LOGIN', ''),
    'ldapPassword' => env('LDAP_PASSWORD', ''),
    'ldapSearchBase' => env('LDAP_SEARCH_BASE', ''),

    /**
     * Oauth: url интеграционного api для экспорта пользователей
     * При указании домена (хоста) - следует помнить, где размещаются приложения
     * Если это докер контейнеры, то следует учитывать как контейнеры друг друга видят в сети
     */
    'authServiceIntegrationApiUrl' => env('AUTH_HOST', '') . '/integration/api/v1/users',
];
