<?php

declare(strict_types=1);

namespace App\Site\Presentation\Http\Controller;

use App\Site\Application\Command\CreateProtocolCommand;
use Illuminate\Http\RedirectResponse;
use Random\RandomException;
use Spatie\RouteAttributes\Attributes\Get;

final readonly class StatcardController
{
    public function __construct(private CreateProtocolCommand $protocols)
    {
    }

    /**
     * Создаёт протокол.
     *
     * @throws RandomException
     */
    #[Get('/statcard/protocol')]
    public function protocol(): RedirectResponse
    {
        $this->protocols->create();

        return new RedirectResponse('/');
    }
}
