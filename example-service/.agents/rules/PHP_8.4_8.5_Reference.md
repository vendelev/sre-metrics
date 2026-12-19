# PHP 8.4 и 8.5: ориентиры для проекта

Проверено по официальному руководству PHP 21.10.2026.
Проект требует PHP `^8.5` в `backend/composer.json` (путь от корня целевого проекта).
Справочник помогает выбрать синтаксис, но не заменяет проверки в PHP-контейнере проекта.
Не меняй существующий код только ради новой возможности языка.

## Источники версий и совместимости

- [Миграция на PHP 8.4](https://www.php.net/manual/en/migration84.php).
- [Миграция на PHP 8.5](https://www.php.net/manual/en/migration85.php).
- [Поддерживаемые версии](https://www.php.net/supported-versions.php).

Сроки active/security support сверяй по последней ссылке: это разные этапы,
а дата окончания security support не означает продолжение active support.
Прогнозы будущих релизов не являются основанием для выбора синтаксиса в этом проекте.

## Возможности PHP 8.4

### Свойства и создание объектов

- Property hooks позволяют объявлять логику `get`/`set`; свойство может быть виртуальным или иметь backing value.
- Asymmetric visibility разделяет видимость чтения и записи, например `public private(set)`.
- Вызов метода после `new ClassName(...)` не требует внешних скобок.
- Lazy objects создаются через Reflection; это инструмент библиотек и инфраструктуры,
  а не обязательная замена обычному DI в прикладном коде.

`final` запрещает наследование и не означает immutable. Для DTO и ValueObject применяй `readonly`
по смыслу; Eloquent-модель с изменяемым состоянием не превращай в readonly-класс.

Пример виртуального свойства и валидации при записи через hook:

```php
final class User
{
    public function __construct(
        public string $firstName,
        public string $lastName,
    ) {}

    public string $fullName {
        get => $this->firstName . ' ' . $this->lastName;
    }

    public string $email {
        set(string $value) {
            if (filter_var($value, FILTER_VALIDATE_EMAIL) === false) {
                throw new ValueError('Некорректный email');
            }

            $this->email = $value;
        }
    }
}
```

Асимметричная видимость допускает изменение внутри класса, но запрещает внешнюю запись:

```php
final class Post
{
    public private(set) int $views = 0;

    public function incrementViews(): void
    {
        $this->views++;
    }
}

$post = new Post();
$post->incrementViews();
echo $post->views; // 1; присваивание $post->views = 5 снаружи запрещено.
```

### Функции и расширения

- `array_find()` возвращает первое значение, удовлетворяющее предикату, или `null`, если совпадений нет.
- `array_find_key()` возвращает ключ первого совпадения или `null`, если совпадений нет.
- `array_any()` возвращает `true`, если хотя бы один элемент удовлетворяет предикату; для пустого массива — `false`.
- `array_all()` возвращает `true`, если все элементы удовлетворяют предикату; для пустого массива — `true`.
- `mb_trim`, `mb_ltrim`, `mb_rtrim` работают с многобайтовыми пробельными символами.
- `Dom\HTMLDocument` и новый DOM API поддерживают HTML5.
- `BcMath\Number` предоставляет объектные операции произвольной точности.
- `#[Deprecated]` помечает устаревшие функции, методы и константы класса.

Возможность в версии PHP не гарантирует наличие необязательного расширения в образе.
Проверяй необходимые `ext-*` в Composer и фактическом контейнере до добавления зависимости.

Объектный BCMath API позволяет выполнять десятичные операции без преобразования к `float`:

```php
use BcMath\Number;

$left = new Number('10.5');
$right = new Number('3.2');

echo $left + $right; // 13.7
echo $left * $right; // 33.60
```

Передавай десятичные значения строками, чтобы не вносить погрешность `float` до создания `Number`.

Подробности: [новые возможности PHP 8.4](https://www.php.net/manual/en/migration84.new-features.php)
и [новые функции](https://www.php.net/manual/en/migration84.new-functions.php).

## Возможности PHP 8.5

### Оператор конвейера

`|>` передаёт результат слева как аргумент callable справа.
Для именованной функции используй first-class callable, а лямбду заключай в скобки:

```php
$slug = '  PHP 8.5  '
    |> trim(...)
    |> (static fn(string $value): string => str_replace(' ', '-', $value))
    |> strtolower(...);
```

Используй конвейер для читаемых преобразований; сложную бизнес-логику оставляй в именованных методах.
Спецификация: [pipe operator](https://www.php.net/manual/en/language.operators.functional.php).

### Клонирование с изменениями

`clone($object, ['property' => $value])` поддерживает переинициализацию свойств при клонировании,
включая readonly. Это создание другого объекта, а не разрешение менять исходный readonly-объект.
Учитывай видимость свойств и поведение `__clone()`.

```php
final readonly class Book
{
    public function __construct(
        public string $title,
        public string $author,
    ) {}

    public function withTitle(string $title): self
    {
        return clone($this, ['title' => $title]);
    }
}

$book = new Book('PHP 8.4', 'Автор');
$updated = $book->withTitle('PHP 8.5');
// $book->title остаётся 'PHP 8.4'; $updated->title — 'PHP 8.5'.
```

### Атрибуты и константные выражения

- `#[NoDiscard]` предупреждает об игнорировании возвращённого значения.
  Явное намеренное игнорирование можно обозначить приведением `(void)`.
- Статические замыкания и first-class callables поддерживаются в допустимых константных контекстах,
  включая аргументы атрибутов. Ограничения контекста сверяй с руководством.
- Атрибуты поддерживаются у неклассовых констант; `#[Override]` также применяется к свойствам.
- Asymmetric visibility доступна и для static-свойств.

Фрагмент без зависимостей от приложения:

```php
#[NoDiscard]
function concatenate(string $left, string $right): string
{
    return $left . $right;
}

$value = concatenate('a', 'b');
```

### Массивы и URI

- `array_first()` и `array_last()` возвращают первый/последний элемент или `null` для пустого массива.
- Расширение URI предоставляет парсеры по RFC 3986 и WHATWG.
  Классы: `Uri\Rfc3986\Uri` и `Uri\WhatWg\Url` соответственно.
  Для чувствительных к безопасности URL выбирай явный стандарт и валидируй допустимую схему/хост;
  один разбор строки сам по себе не делает внешний адрес безопасным.

Подробности: [новые возможности PHP 8.5](https://www.php.net/manual/en/migration85.new-features.php),
[новые функции](https://www.php.net/manual/en/migration85.new-functions.php)
и [новые классы](https://www.php.net/manual/en/migration85.new-classes.php).

## Проверка миграции

### Важные устаревшие возможности PHP 8.5

- Неканонические приведения `(boolean)`, `(integer)`, `(double)`, `(binary)` deprecated;
  используй `(bool)`, `(int)`, `(float)`, `(string)` соответственно.
- Backtick-оператор как алиас `shell_exec()` deprecated. Замена синтаксиса сама по себе
  не делает запуск shell-команд безопасным.
- Разделитель `;` после условия `case` deprecated; используй `:`.
- Использование `null` как ключа массива и в `array_key_exists()` deprecated;
  если нужен ключ пустой строки, передавай `''` явно.
- `__sleep()` и `__wakeup()` soft-deprecated: предпочитай `__serialize()` и `__unserialize()`.
  Soft-deprecation — рекомендация отказаться от API, без предупреждения `E_DEPRECATED` за само его использование.

Список не исчерпывающий; полный перечень и особенности миграции проверяй по ссылкам ниже.

Проверяй не только новый синтаксис, но и несовместимости, предупреждения и доступность расширений:

- [Несовместимости PHP 8.4](https://www.php.net/manual/en/migration84.incompatible.php).
- [Устаревшие возможности PHP 8.4](https://www.php.net/manual/en/migration84.deprecated.php).
- [Несовместимости PHP 8.5](https://www.php.net/manual/en/migration85.incompatible.php).
- [Устаревшие возможности PHP 8.5](https://www.php.net/manual/en/migration85.deprecated.php).

JIT, OPcache и расширения настраиваются в окружении: не выводи их состояние только из номера версии языка.
Стиль и проверки проекта определяются [CodeStyle](CodeStyle.md), Composer и конфигурациями инструментов.
