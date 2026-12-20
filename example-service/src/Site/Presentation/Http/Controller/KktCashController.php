<?php

declare(strict_types=1);

namespace App\Site\Presentation\Http\Controller;

use App\Site\Application\UseCase\PrintCashReceiptUseCase;
use Illuminate\Http\RedirectResponse;
use Spatie\RouteAttributes\Attributes\Get;
use Throwable;

final readonly class KktCashController
{
    public function __construct(private PrintCashReceiptUseCase $receipts)
    {
    }

    /**
     * Имитирует печать ожидающего чека.
     * @throws Throwable
     */
    #[Get('/cash/print')]
    public function print(): RedirectResponse
    {
        $this->receipts->print();

        return new RedirectResponse('/');
    }
}
