<?php

declare(strict_types=1);

namespace App\Core\Domain;

use OpenApi\Attributes as OA;

/**
 * @see https://github.com/zircote/swagger-php/blob/master/Examples/Readme.md
 * @see https://zircote.github.io/swagger-php/reference/attributes.html
 * @see https://zircote.github.io/swagger-php/guide/cookbook.html#default-security-scheme-for-all-endpoints
 * @see https://learn.openapis.org/specification/paths.html
 */
#[OA\Info(
    version: '1.0.0',
    title: 'Приёмы',
)]
#[OA\Components(
    securitySchemes: [
        new OA\SecurityScheme(
            securityScheme: 'bearerAuth',
            type: 'http',
            name: 'Authorization',
            in: 'header',
            bearerFormat: 'JWT',
            scheme: 'bearer'
        )
    ]
)]
#[OA\OpenApi(
    security: [['bearerAuth' => []]]
)]
#[OA\Get(
    path: '/service/b/healthcheck',
    operationId: 'healthcheck',
    summary: 'Проверка работоспособности сервиса',
    security: [],
    tags: ['System'],
    responses: [
        new OA\Response(
            response: 200,
            description: 'Сервис доступен',
            content: new OA\MediaType(
                mediaType: 'text/html',
                schema: new OA\Schema(type: 'string')
            )
        )
    ]
)]
final readonly class OpenApiSpec
{
}
