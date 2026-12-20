<?php

declare(strict_types=1);

namespace App\Site\Presentation\Http\Controller;

use App\Site\Application\Command\RecordPatientMessageCommand;
use App\Site\Application\Command\RecordPatientPassageCommand;
use Illuminate\Http\RedirectResponse;
use Random\RandomException;
use Spatie\RouteAttributes\Attributes\Get;

final readonly class PatientController
{
    public function __construct(
        private RecordPatientPassageCommand $passages,
        private RecordPatientMessageCommand $messages,
    ) {
    }

    /**
     * Регистрирует вход пациента.
     */
    #[Get('/patient/enter')]
    public function enter(): RedirectResponse
    {
        $this->passages->recordEntry();

        return new RedirectResponse('/');
    }

    /**
     * Регистрирует выход пациента.
     */
    #[Get('/patient/exit')]
    public function exit(): RedirectResponse
    {
        $this->passages->recordExit();

        return new RedirectResponse('/');
    }

    /**
     * Имитирует отправку SMS пациенту.
     *
     * @throws RandomException
     */
    #[Get('/patient/sms')]
    public function sms(): RedirectResponse
    {
        $this->messages->recordSms();

        return new RedirectResponse('/');
    }

    /**
     * Имитирует отправку email пациенту.
     *
     * @throws RandomException
     */
    #[Get('/patient/email')]
    public function email(): RedirectResponse
    {
        $this->messages->recordEmail();

        return new RedirectResponse('/');
    }
}
