<?php

declare(strict_types=1);

namespace Tests\Suite\Core\Presentation\Config;

use Dotenv\Repository\Adapter\PutenvAdapter;
use Dotenv\Repository\RepositoryBuilder;
use Dotenv\Repository\RepositoryInterface;
use Override;
use PHPUnit\Framework\Attributes\BackupGlobals;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestDox;
use PHPUnit\Framework\TestCase;

#[BackupGlobals(true)]
final class OpenTelemetryConfigTest extends TestCase
{
    private RepositoryInterface $environment;

    /** @var array<string, string|false> */
    private array $previousProcessEnvironment = [];

    #[Override]
    protected function setUp(): void
    {
        parent::setUp();
        $this->environment = RepositoryBuilder::createWithDefaultAdapters()
            ->addAdapter(PutenvAdapter::class)
            ->make();

        foreach (
            [
                'OTEL_ENABLED', 'OTEL_SDK_DISABLED', 'OTEL_RESOURCE_ATTRIBUTES',
                'OTEL_TRACES_EXPORTER', 'OTEL_METRICS_EXPORTER', 'OTEL_LOGS_EXPORTER',
                'OTEL_TRACES_SAMPLER', 'OTEL_TRACES_SAMPLER_ARG',
                'OTEL_TRACES_SAMPLER_PARENT', 'OTEL_TRACES_SAMPLER_TYPE',
                'OTEL_TRACES_SAMPLER_TRACEIDRATIO_RATIO',
            ] as $name
        ) {
            $this->previousProcessEnvironment[$name] = getenv($name);
            $this->environment->clear($name);
        }
    }

    #[Override]
    protected function tearDown(): void
    {
        // BackupGlobals не восстанавливает окружение процесса.
        foreach ($this->previousProcessEnvironment as $name => $value) {
            putenv($value === false ? $name : $name . '=' . $value);
        }

        parent::tearDown();
    }

    #[TestDox('Namespace стенда разбирается как Resource-атрибут')]
    public function testResourceAttributes(): void
    {
        $this->setEnvironment(
            'OTEL_RESOURCE_ATTRIBUTES',
            'service.namespace=mis-3239,deployment.environment.name=testing'
        );
        $config = $this->configuration();

        self::assertSame('mis-3239', $config['resource_attributes']['service.namespace']);
        self::assertSame('testing', $config['resource_attributes']['deployment.environment.name']);
    }

    #[TestDox('Стандартный none преобразуется в пакетный null-driver')]
    public function testExporterNames(): void
    {
        $this->setEnvironment('OTEL_TRACES_EXPORTER', 'otlp');
        $this->setEnvironment('OTEL_METRICS_EXPORTER', 'otlp');
        $this->setEnvironment('OTEL_LOGS_EXPORTER', 'none');
        $config = $this->configuration();

        self::assertSame('otlp', $config['traces']['exporter']);
        self::assertSame('otlp', $config['metrics']['exporter']);
        self::assertSame('null', $config['logs']['exporter']);
    }

    #[TestDox('Отключение через OTEL_SDK_DISABLED тоже учитывается')]
    public function testSdkDisabledFlag(): void
    {
        $this->setEnvironment('OTEL_ENABLED', 'true');
        $this->setEnvironment('OTEL_SDK_DISABLED', 'true');
        self::assertTrue($this->configuration()['disabled']);
    }

    #[DataProvider('samplers')]
    #[TestDox('Стандартный OTEL_TRACES_SAMPLER переопределяет sampler Keepsuit')]
    public function testStandardSampler(string $standard, bool $parent, string $type): void
    {
        $this->setEnvironment('OTEL_TRACES_SAMPLER', $standard);
        $this->setEnvironment('OTEL_TRACES_SAMPLER_ARG', '0.25');
        $config = $this->configuration();

        self::assertSame($parent, $config['traces']['sampler']['parent']);
        self::assertSame($type, $config['traces']['sampler']['type']);
        self::assertSame(0.25, $config['traces']['sampler']['args']['ratio']);
    }

    /** @return iterable<string, array{string, bool, string}> */
    public static function samplers(): iterable
    {
        yield 'parent always on' => ['parentbased_always_on', true, 'always_on'];
        yield 'parent ratio' => ['parentbased_traceidratio', true, 'traceidratio'];
        yield 'always on' => ['always_on', false, 'always_on'];
        yield 'ratio' => ['traceidratio', false, 'traceidratio'];
    }

    #[TestDox('Явные пакетные настройки Keepsuit сохраняют приоритет')]
    public function testPackageSamplerOverride(): void
    {
        $this->setEnvironment('OTEL_TRACES_SAMPLER', 'parentbased_always_on');
        $this->setEnvironment('OTEL_TRACES_SAMPLER_TYPE', 'traceidratio');
        $this->setEnvironment('OTEL_TRACES_SAMPLER_PARENT', 'false');
        $this->setEnvironment('OTEL_TRACES_SAMPLER_TRACEIDRATIO_RATIO', '0.1');
        $config = $this->configuration();

        self::assertFalse($config['traces']['sampler']['parent']);
        self::assertSame('traceidratio', $config['traces']['sampler']['type']);
        self::assertSame(0.1, $config['traces']['sampler']['args']['ratio']);
    }

    #[TestDox('Отключение OTEL для КБ не превращает строку false в true')]
    public function testDisabledFlag(): void
    {
        $this->setEnvironment('OTEL_ENABLED', 'false');
        self::assertTrue($this->configuration()['disabled']);
        $this->setEnvironment('OTEL_ENABLED', 'true');
        self::assertFalse($this->configuration()['disabled']);
    }

    private function setEnvironment(string $name, string $value): void
    {
        $this->environment->set($name, $value);
    }

    /** @return array<string, mixed> */
    private function configuration(): array
    {
        return include dirname(__DIR__, 5) . '/config/opentelemetry.php';
    }
}
