<?php

declare(strict_types=1);

namespace App\Site\Domain;

interface CashTask
{
    public const string TYPE_PRINT_CHECK = 'PRINT_CHECK';
    public const string STATUS_NEW = '0';
    public const string STATUS_COMPLETED = '1';
    public const string STATUS_CLOSED = '2';
    public const int RESULT_SUCCESS = 0;
}
