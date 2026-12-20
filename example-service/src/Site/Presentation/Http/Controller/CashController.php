<?php

declare(strict_types=1);

namespace App\Site\Presentation\Http\Controller;

use App\Site\Application\Command\SendCashReceiptCommand;
use App\Site\Application\UseCase\PrintCashReceiptUseCase;
use Illuminate\Http\RedirectResponse;
use Spatie\RouteAttributes\Attributes\Get;
use Throwable;

final readonly class CashController
{
    public function __construct(
        private SendCashReceiptCommand $receipts,
        private PrintCashReceiptUseCase $printUseCase
    ) {
    }

    /**
     * Отправляет чек на печать.
     */
    #[Get('/cash/send')]
    public function send(): RedirectResponse
    {
        $this->receipts->send();

        return new RedirectResponse('/');
    }

    /**
     * Имитирует печать ожидающего чека.
     * @throws Throwable
     */
    #[Get('/cash/print')]
    public function print(): RedirectResponse
    {
        $this->printUseCase->print();

        return new RedirectResponse('/');
    }
}
