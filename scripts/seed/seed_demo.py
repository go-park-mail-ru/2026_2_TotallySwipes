"""Создаёт демо-пользователей через API: регистрация, онбординг анкеты, фото и прохождение теста."""
import argparse
import concurrent.futures
import datetime
import json
import sys
import urllib.error
import urllib.request
import uuid
from pathlib import Path

HERE = Path(__file__).parent

# Общие демо-данные: имена, интересы и цели знакомства выбираются по кругу.
# Пароль одинаковый для всех аккаунтов; хеширование выполняет API.
PASSWORD = "DemoPass123!"
FEMALE_NAMES = ["Анна", "Мария", "София", "Алиса", "Полина",
                "Екатерина", "Дарья", "Елизавета", "Виктория", "Анастасия",
                "Ксения", "Варвара", "Вероника", "Александра", "Ульяна",
                "Ольга", "Татьяна", "Наталья", "Ирина", "Светлана",
                "Юлия", "Марина", "Алёна", "Кристина", "Валерия",
                "Милана", "Ева", "Арина", "Диана", "Василиса",
                "Злата", "Яна", "Карина", "Маргарита", "Надежда"]
MALE_NAMES = ["Александр", "Дмитрий", "Максим", "Иван", "Артём",
              "Михаил", "Никита", "Егор", "Андрей", "Илья",
              "Кирилл", "Алексей", "Сергей", "Роман", "Даниил",
              "Тимофей", "Матвей", "Владимир", "Павел", "Николай",
              "Глеб", "Фёдор", "Лев", "Марк", "Константин",
              "Григорий", "Степан", "Денис", "Антон", "Евгений",
              "Ярослав", "Арсений", "Олег", "Виктор", "Василий"]
DESCRIPTIONS = ["Люблю утренние пробежки, книги и разговоры за чашкой кофе.",
                "В свободное время хожу в театр и открываю новые места в городе.",
                "Рисую акварелью, путешествую и собираю впечатления.",
                "Люблю настольные игры, домашнюю выпечку и уютные вечера.",
                "Увлекаюсь фотографией и прогулками на природе.",
                "Хожу в походы, катаюсь на велосипеде и мечтаю увидеть Алтай.",
                "Занимаюсь йогой и люблю спокойные прогулки у воды.",
                "Играю на фортепиано и часто бываю на концертах.",
                "Люблю плавание, кино и встречи с друзьями.",
                "Делаю керамику и ищу вдохновение в музеях.",
                "Танцую, читаю романы и пробую новые рецепты.",
                "Выращиваю цветы и люблю проводить выходные за городом.",
                "Люблю длинные прогулки, выставки и хорошие истории.",
                "Путешествую по России и фотографирую архитектуру.",
                "Ценю чувство юмора, искренность и совместные приключения.",
                "Играю в футбол по выходным и болею за свою команду.",
                "Программирую, собираю лего и смотрю научпоп.",
                "Катаюсь на сноуборде зимой и на сапе летом.",
                "Готовлю пасту лучше, чем в ресторане, и готов это доказать.",
                "Хожу в зал, слушаю подкасты и учу испанский."]
# Ключи из справочника tag (миграция 000002); подписи показывает фронтенд.
TAGS = ["coffee", "books", "music", "hiking", "bicycle", "travel", "photo",
        "board_games", "cooking", "running", "painting", "movies", "concerts", "animals"]
# Ключи целей знакомства; подписи показывает фронтенд.
GOALS = ["friendship", "relationship", "casual"]
# Разрешённые расширения фотографий и MIME-типы для их загрузки.
CONTENT_TYPES = {".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}

# Группы пользователей: пол, имена, префикс почты, каталоги с фото и диапазон роста.
# Женщины сохраняют прежние адреса demo01…, чтобы повторный запуск дозаполнял старые аккаунты.
GROUPS = {
    "female": {"names": FEMALE_NAMES, "email": "demo{:02}@example.com",
               "photos": [HERE / "photos", HERE / "35_women_photos" / "images"], "height": (155, 30)},
    "male": {"names": MALE_NAMES, "email": "demo_m{:02}@example.com",
             "photos": [HERE / "images_mens"], "height": (170, 25)},
}


def multipart(files):
    # Собираем multipart/form-data: уникальная граница разделяет файлы.
    boundary = uuid.uuid4().hex
    body = bytearray()
    # Добавляем имя файла, MIME-тип и исходные байты фотографии.
    for name, path in files:
        body += (f'--{boundary}\r\nContent-Disposition: form-data; name="{name}"; filename="{path.name}"\r\n'
                 f'Content-Type: {CONTENT_TYPES[path.suffix.lower()]}\r\n\r\n').encode()
        body += path.read_bytes() + b"\r\n"
    # Закрывающая граница обозначает конец тела запроса.
    body += f"--{boundary}--\r\n".encode()
    return bytes(body), f"multipart/form-data; boundary={boundary}"


# CSRF-токен (double-submit: cookie csrf_token == заголовок X-CSRF-Token).
# Получаем один раз через GET /auth/csrf и подставляем во все запросы.
CSRF = None

# Координаты города для демо-анкет (по умолчанию центр Москвы), задаются через --lat/--lon.
LOCATION = (55.7558, 37.6173)


def request(url, data=None, content_type=None, token=None, method=None):
    # Запрос с телом по умолчанию отправляется как POST, без тела — как GET.
    req = urllib.request.Request(url, data=data, method=method or ("POST" if data is not None else "GET"))
    if content_type:
        req.add_header("Content-Type", content_type)
    # API авторизует пользователя по cookie, полученной при регистрации.
    cookies = []
    if token:
        cookies.append(f"access_token={token}")
    if CSRF:
        cookies.append(f"csrf_token={CSRF}")
        req.add_header("X-CSRF-Token", CSRF)
    if cookies:
        req.add_header("Cookie", "; ".join(cookies))
    # Возвращаем статус, заголовки и тело даже при HTTP-ошибке:
    # вызывающий код решает, пропустить аккаунт или остановить скрипт.
    try:
        with urllib.request.urlopen(req) as resp:
            return resp.status, resp.headers, resp.read()
    except urllib.error.HTTPError as e:
        return e.code, e.headers, e.read()
    except urllib.error.URLError as e:
        sys.exit(f"API недоступен ({url}): {e.reason}")


def access_token(headers):
    # Из Set-Cookie извлекаем только значение access_token, без атрибутов cookie.
    for cookie in headers.get_all("Set-Cookie") or []:
        name, _, rest = cookie.partition("=")
        if name == "access_token":
            return rest.split(";", 1)[0]
    return None


def birth_date(i):
    # Получаем возраст 21–30 лет с добавлением 0–5 месяцев.
    # День ограничен 28, чтобы дата существовала в любом месяце.
    today = datetime.date.today()
    months = today.year * 12 + today.month - 1 - (21 + i % 10) * 12 - i % 6
    return datetime.date(months // 12, months % 12 + 1, min(today.day, 28)).isoformat()


def collect_photos(dirs):
    # Фото из каждого каталога в стабильном порядке; каталоги идут в заданной последовательности.
    photos = []
    for d in dirs:
        photos += sorted(p for p in Path(d).glob("*") if p.suffix.lower() in CONTENT_TYPES)
    return photos


def seed_user(api, email, sex, group, i, seed, photos):
    """Создаёт или дозаполняет одного пользователя. i — номер внутри группы, seed — сквозной номер для разнообразия."""
    # Регистрация - только почта и пароль; анкета создаётся пустой.
    # Если аккаунт уже есть (прошлый запуск мог упасть посередине), входим
    # и дозаполняем только то, чего не хватает: анкету, фото и тест.
    credentials = json.dumps({"email": email, "password": PASSWORD}).encode()
    status, headers, resp = request(f"{api}/auth/register", credentials, "application/json")
    created = status == 201
    if status == 409:
        status, headers, resp = request(f"{api}/auth/login", credentials, "application/json")
    # Для следующих запросов необходима сессия пользователя.
    token = access_token(headers)
    if status not in (200, 201) or not token:
        sys.exit(f"{email}: вход {status} {resp.decode()}")
    missing = json.loads(resp)["missing"]

    # Онбординг одним PATCH: обязательные поля, описание и интересы.
    # Чётным аккаунтам даём 5 интересов, нечётным — 6; внутри анкеты повторов нет.
    if any(field not in ("photos", "search_filter") for field in missing):
        names = group["names"]
        height_from, height_span = group["height"]
        profile = {
            "name": names[(i - 1) % len(names)],
            "birth_date": birth_date(seed),
            "sex": sex,
            "dating_goal": GOALS[seed % 3],
            "about_me": DESCRIPTIONS[(seed - 1) % len(DESCRIPTIONS)],
            "education": ["secondary", "vocational", "incomplete_higher", "higher", "degree"][seed % 5],
            "smoking": ["negative", "neutral", "positive"][seed % 3],
            "alcohol": ["negative", "neutral", "positive"][(seed + 1) % 3],
            "height": height_from + seed % height_span,
            "tags": [TAGS[(seed - 1 + j) % len(TAGS)] for j in range(5 + seed % 2)],
        }
        status, _, resp = request(f"{api}/profile/me", json.dumps(profile).encode(), "application/json", token, "PATCH")
        if status != 200:
            sys.exit(f"{email}: анкета {status} {resp.decode()}")

    # Фильтр ленты обязателен: показываем всех от 18 до 100.
    if "search_filter" in missing:
        search = json.dumps({"sex": "all", "age_from": 18, "age_to": 100}).encode()
        status, _, resp = request(f"{api}/filters/me", search, "application/json", token, "PUT")
        if status != 200:
            sys.exit(f"{email}: фильтр {status} {resp.decode()}")

    # Загружаем одну фотографию. Если модерация отклонила её (422), пробуем следующую из списка.
    if "photos" in missing:
        for n in range(len(photos)):
            photo = photos[(i - 1 + n) % len(photos)]
            body, content_type = multipart([("photo", photo)])
            status, _, resp = request(f"{api}/profile/me/photos", body, content_type, token)
            if status != 422:
                break
            print(f"{email}: фото {photo.name} отклонено — {json.loads(resp)['error']['code']}, беру следующее")
        if status != 201:
            sys.exit(f"{email}: фото {photo.name} {status} {resp.decode()}")

    # Лента джойнит user_location: без города анкета в выдачу не попадает.
    # Локация задаётся через предпросмотр (обратный геокодинг) и подтверждение.
    status, _, resp = request(f"{api}/location/me", token=token)
    if status != 200:
        sys.exit(f"{email}: локация {status} {resp.decode()}")
    # API без сохранённой локации может вернуть null вместо {"location": null}.
    if (json.loads(resp) or {}).get("location") is None:
        lat, lon = LOCATION
        # Небольшой разброс в пределах города, чтобы точки не совпадали.
        coords = {"latitude": lat + (seed % 7 - 3) * 0.01, "longitude": lon + (seed % 5 - 2) * 0.01}
        status, _, resp = request(f"{api}/location/me/preview", json.dumps(coords).encode(), "application/json", token)
        if status != 200:
            sys.exit(f"{email}: предпросмотр локации {status} {resp.decode()}")
        preview_id = json.loads(resp)["preview_id"]
        status, _, resp = request(f"{api}/location/me", json.dumps({"preview_id": preview_id}).encode(),
                                  "application/json", token, "PUT")
        if status != 200:
            sys.exit(f"{email}: сохранение локации {status} {resp.decode()}")
        print(f"{email}: город проставлен — {json.loads(resp)['location']['city']}")

    # Тест проходим, только если он ещё не пройден.
    status, _, resp = request(f"{api}/tests/results/me", token=token)
    if status not in (200, 404):
        sys.exit(f"{email}: результат теста {status} {resp.decode()}")
    if status == 200:
        print(f"{email}: уже есть, пропускаю" if not missing else f"{email}: дозаполнен, тест уже пройден")
        return

    # Загружаем текущий тест, чтобы взять ID вопросов из ответа API.
    status, _, resp = request(f"{api}/tests/current", token=token)
    if status != 200:
        sys.exit(f"{email}: тест {status} {resp.decode()}")
    test = json.loads(resp)
    # Генерируем воспроизводимые ответы от 1 до 7, разные для аккаунтов и вопросов.
    answers = [{"question_id": q["id"], "value": 1 + (seed * 3 + n * 5) % 7} for n, q in enumerate(test["questions"])]

    # Отправляем ответы: API сохраняет прохождение и рассчитывает тип личности.
    status, _, resp = request(f"{api}/tests/{test['test_id']}/results",
                              json.dumps({"answers": answers}).encode(), "application/json", token)
    if status != 201:
        sys.exit(f"{email}: ответы {status} {resp.decode()}")
    print(f"{email}: {'создан' if created else 'дозаполнен'}, тип личности {json.loads(resp)['personality_type']}")


def main():
    # Параметры запуска: адрес API, каталоги фото и число пользователей каждого пола.
    # По умолчанию создаётся столько пользователей, сколько найдено фото, — у каждого своё.
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--api", default="http://localhost:8080", help="адрес API")
    parser.add_argument("--women", type=int, help="сколько женщин создать (по умолчанию — по числу фото)")
    parser.add_argument("--men", type=int, help="сколько мужчин создать (по умолчанию — по числу фото)")
    parser.add_argument("--women-photos", nargs="+", type=Path, help="каталоги с женскими фото")
    parser.add_argument("--men-photos", nargs="+", type=Path, help="каталоги с мужскими фото")
    parser.add_argument("--lat", type=float, default=55.7558, help="широта города анкет (по умолчанию Москва)")
    parser.add_argument("--lon", type=float, default=37.6173, help="долгота города анкет (по умолчанию Москва)")
    parser.add_argument("--workers", type=int, default=6, help="сколько анкет создавать одновременно")
    args = parser.parse_args()

    global LOCATION
    LOCATION = (args.lat, args.lon)

    # Все запросы ниже используют общий префикс версии API.
    api = args.api.rstrip("/") + "/api/v1"

    # Без CSRF-токена API отвечает 403 CSRF_INVALID на любые POST/PATCH/PUT.
    global CSRF
    status, _, resp = request(f"{api}/auth/csrf")
    if status != 200:
        sys.exit(f"CSRF-токен: {status} {resp.decode()}")
    CSRF = json.loads(resp)["csrf_token"]

    plan = [("female", args.women, args.women_photos), ("male", args.men, args.men_photos)]

    seed = 0
    jobs = []
    for sex, count, dirs in plan:
        group = GROUPS[sex]
        photos = collect_photos(dirs or group["photos"])
        if count is None:
            count = len(photos)
        if count == 0:
            continue
        # Без фото онбординг не завершить; если фото меньше, чем пользователей, они повторяются.
        if not photos:
            sys.exit(f"{sex}: нет фото в {', '.join(map(str, dirs or group['photos']))}")
        print(f"== {sex}: {count} польз., {len(photos)} фото")
        for i in range(1, count + 1):
            seed += 1
            jobs.append((api, group["email"].format(i), sex, group, i, seed, photos))

    # Ошибка одной анкеты не останавливает остальные; в конце выводим все сбои.
    errors = []
    with concurrent.futures.ThreadPoolExecutor(max_workers=args.workers) as pool:
        for future in [pool.submit(seed_user, *job) for job in jobs]:
            try:
                future.result()
            except (Exception, SystemExit) as e:
                errors.append(str(e) or repr(e))
    if errors:
        sys.exit(f"Не созданы {len(errors)} из {len(jobs)}:\n" + "\n".join(errors))
    print(f"Готово: {len(jobs)} анкет")


# Запускаем наполнение только при прямом вызове файла, а не при импорте.
if __name__ == "__main__":
    main()
