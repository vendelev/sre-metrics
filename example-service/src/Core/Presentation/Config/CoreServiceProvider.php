<?php

declare(strict_types=1);

namespace App\Core\Presentation\Config;

use App\Core\Domain\LoginEventSenderInterface;
use App\Core\Infrastructure\Http\LoginEventSender;
use GuzzleHttp\Client;
use GuzzleHttp\ClientInterface;
use Illuminate\Support\ServiceProvider;
use Override;

final class CoreServiceProvider extends ServiceProvider
{
    #[Override]
    public function register(): void
    {
        $this->app->bind(ClientInterface::class, Client::class);
        $this->app->bind(LoginEventSenderInterface::class, LoginEventSender::class);
    }
}
