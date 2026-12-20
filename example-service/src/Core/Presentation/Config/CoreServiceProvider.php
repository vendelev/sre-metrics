<?php

declare(strict_types=1);

namespace App\Core\Presentation\Config;

use App\Core\Domain\CorrelationSetterInterface;
use App\Core\Domain\LoginEventSenderInterface;
use App\Core\Infrastructure\Http\CorrelationSetter;
use App\Core\Infrastructure\Http\LoginEventSender;
use GuzzleHttp\Client;
use GuzzleHttp\ClientInterface;
use Illuminate\Support\ServiceProvider;
use Illuminate\Support\Facades\Http;
use Psr\Http\Message\RequestInterface;
use Override;

final class CoreServiceProvider extends ServiceProvider
{
    #[Override]
    public function register(): void
    {
        $this->app->bind(ClientInterface::class, Client::class);
        $this->app->bind(LoginEventSenderInterface::class, LoginEventSender::class);
        $this->app->bind(CorrelationSetterInterface::class, CorrelationSetter::class);
    }

    public function boot(): void
    {
        Http::globalRequestMiddleware(static function (RequestInterface $outgoing): RequestInterface {
            if ($outgoing->hasHeader('X-Correlation-Id')) {
                return $outgoing;
            }

            $correlationId = request()->attributes->get('correlationId');

            if (empty($correlationId)) {
                return $outgoing;
            }

            return $outgoing->withHeader('X-Correlation-Id', $correlationId);
        });
    }
}
