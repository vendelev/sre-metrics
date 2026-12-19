<?php

declare(strict_types=1);

use Rector\CodingStyle\Rector\Catch_\CatchExceptionNameMatchingTypeRector;
use Rector\Config\RectorConfig;
use Rector\DeadCode\Rector\ClassMethod\RemoveUnusedPublicMethodParameterRector;
use Rector\DeadCode\Rector\ClassMethod\RemoveUselessParamTagRector;
use Rector\Set\ValueObject\SetList;
use Rector\ValueObject\PhpVersion;

return RectorConfig::configure()
    ->withPaths([
        __DIR__ . '/bootstrap',
        __DIR__ . '/config',
        __DIR__ . '/public',
        __DIR__ . '/src',
        __DIR__ . '/tests',
    ])
    ->withParallel()
    ->withCache(__DIR__ . '/storage/temp/rector')
    ->withPhpSets(php86: true)
    ->withPhpVersion(PhpVersion::PHP_86)
    ->withComposerBased(phpunit: true, laravel: true)
    ->withSets([
        SetList::DEAD_CODE,
        SetList::PRIVATIZATION,
        SetList::TYPE_DECLARATION,
        SetList::CODE_QUALITY,
        SetList::CODING_STYLE,
        SetList::TYPE_DECLARATION_DOCBLOCKS,
    ])
    ->withSkip([
        __DIR__ . '/bootstrap/cache',
        RemoveUnusedPublicMethodParameterRector::class,
        RemoveUselessParamTagRector::class,
        CatchExceptionNameMatchingTypeRector::class,
    ]);
