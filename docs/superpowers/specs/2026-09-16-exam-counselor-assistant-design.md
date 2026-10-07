# دستیار هوش مصنوعی برای مشاور کنکور — طراحی V1 (MVP)

**تاریخ:** ۱۴۰۵/۰۶/۲۵ (2026-09-16)
**وضعیت:** تایید شده، آماده برای برنامه‌ریزی پیاده‌سازی

## ۱. هدف محصول

ابزاری برای یک مشاور کنکور (تک‌کاربره، بدون چند-مشاوره در V1) که این چرخه را مدیریت می‌کند:

> مشاور برنامه تعیین می‌کند → دانش‌آموز طی بازه، گزارش روزانه می‌دهد → سیستم پیشرفت را ثبت و تحلیل می‌کند → سیستم برای بازه بعدی پیشنهاد می‌دهد → مشاور بررسی و تأیید می‌کند.

**اصل کلیدی:** AI پیشنهاد می‌دهد؛ مشاور تصمیم می‌گیرد. سیستم هرگز جایگزین قضاوت مشاور نمی‌شود.

## ۲. کاربران

- **مشاور (Primary):** یک حساب واحد (V1 تک‌مشاور است، نه SaaS چند-مستأجری). چندین دانش‌آموز را مدیریت می‌کند.
- **دانش‌آموز (Secondary):** فقط برای دیدن برنامه فعال و ثبت گزارش روزانه وارد می‌شود. بدون پنل والدین در V1.

## ۳. معماری کلی

```text
┌──────────────────┐      REST API      ┌──────────────────┐
│  React/Next.js    │ ◄────────────────► │   Go Backend       │
│  (SPA, Docker)     │                    │   (Gin, Docker)     │
└──────────────────┘                    └─────────┬─────────┘
                                                    │
                                    ┌───────────────┼───────────────┐
                                    ▼                                ▼
                          ┌──────────────────┐           ┌────────────────────┐
                          │  PostgreSQL         │           │  OpenAI/OpenRouter  │
                          │  (Docker, sqlc)       │           │  (HTTP API)           │
                          └──────────────────┘           └────────────────────┘

                        همه پشت nginx (reverse proxy + TLS) روی یک VPS
```

### استک فنی

| لایه | انتخاب | دلیل |
|---|---|---|
| Backend | Go + Gin | router سبک، محبوب، مستندات قوی |
| DB Access | sqlc (SQL خام → کد type-safe) | بخش زیادی از سیستم تحلیل/آمار است؛ کنترل کامل روی کوئری‌های تحلیلی لازم است |
| Database | PostgreSQL | استاندارد، پایدار |
| Frontend | React/Next.js (SPA جدا) | تجربه کاربری روان‌تر برای داشبورد و گزارش روزانه |
| AI | OpenAI یا OpenRouter (سازگار با OpenAI API) | قابل تعویض فقط با تغییر `base_url`/`api_key` |
| Hosting | VPS شخصی | کنترل کامل روی زیرساخت |
| Containerization | Docker + docker-compose (همه سرویس‌ها) | یکسان بودن محیط dev/prod؛ کامپایلر Go فقط داخل کانتینر build (multi-stage Dockerfile)، نیازی به نصب Go روی هاست نیست |

### Docker

- `docker-compose.yml`: سرویس‌های `backend`، `frontend`، `postgres`، `nginx`.
- Backend Dockerfile چندمرحله‌ای: مرحله build با `golang:1.23`‌ (فقط داخل Docker)، مرحله run با image سبک (`alpine`/`distroless`) حاوی فقط باینری نهایی.
- توسعه محلی فقط به Docker/docker-compose نیاز دارد؛ نه نصب Go و نه Node مستقیم روی سیستم دولوپر (Next.js هم می‌تواند در کانتینر dev اجرا شود).

## ۴. مدل داده

```text
counselors (۱ رکورد در V1، ساخته‌شده با seed دستی — بدون signup عمومی)
  id, email, password_hash, name

students
  id, counselor_id→counselors, name, track (رشته), grade (پایه),
  target_rank, exam_date, access_token (unique), pin_hash

subjects   -- تعریف‌شده یک‌بار در پروفایل دانش‌آموز، در همه Planها استفاده مجدد می‌شود
  id, student_id→students, name, level (weak|medium|good),
  resource, note

study_plans
  id, student_id→students, start_date, end_date,
  status (draft | active | completed),
  previous_plan_id→study_plans (nullable — زنجیره تاریخچه)

tasks   -- متعلق به یک Plan، وصل به یک Subject
  id, plan_id→study_plans, subject_id→subjects, title,
  task_type (study | test),
  target_value  -- study: NULL (فقط تیک تکمیل) | test: تعداد کل سوالات هدف

daily_reports   -- یک رکورد به‌ازای هر روز که دانش‌آموز گزارش می‌دهد
  id, student_id→students, plan_id→study_plans, report_date, note
  UNIQUE(student_id, plan_id, report_date)

task_progress   -- ورودی همان روز (نه تجمعی) برای هر Task
  id, task_id→tasks, daily_report_id→daily_reports
  -- برای study:
  is_complete (bool)
  -- برای test:
  correct_count, wrong_count, blank_count   -- اعداد همان روز/جلسه

plan_analyses   -- تحلیل پایان-Plan، یک‌بار تولید می‌شود
  id, plan_id→study_plans, overall_completion_pct,
  subjects_json:
    [{subject_id, completion_pct, score_pct, trend
      (improving|declining|stable), priority (high|medium|low), ai_notes}],
  generated_at
```

### تصمیم‌های طراحی کلیدی

- **subjects در سطح دانش‌آموز، نه Task:** یک‌بار تعریف می‌شود و در همه Planها استفاده مجدد می‌شود تا نام درس بین Planها ثابت بماند و تحلیل روند (trend) معنادار باشد.
- **بدون جدول جدا برای «Suggestion»:** پیشنهاد AI برای Plan بعدی، مستقیماً یک `study_plans` جدید با `status=draft` و Task‌های واقعی است. مشاور مستقیم همان رکوردها را ویرایش می‌کند؛ `Approve Plan` فقط `status` را به `active` تغییر می‌دهد. نیازی به کپی/تبدیل داده نیست.
- **گزارش تست، تجمعی نیست:** دانش‌آموز هر روز فقط عدد **همان روز** را وارد می‌کند (درست/غلط/نزده)؛ سیستم جمع می‌زند. این از خطای جمع‌زدن دستی روزانه توسط دانش‌آموز جلوگیری می‌کند.

### فرمول‌های محاسباتی (Deterministic، بدون LLM)

```text
هر روز، برای هر Task نوع "test":
  attempted_today = correct + wrong + blank

تجمعی در طول Plan:
  attempted_so_far   = Σ attempted_today   (تمام روزها)
  progress%          = min(attempted_so_far / target_value, 100%)
  raw_score           = Σ correct − (Σ wrong / 3)     -- قانون نمره‌منفی کنکور
  score%              = raw_score / attempted_so_far × 100

برای Task نوع "study":
  progress = تکمیل‌شده اگر هر گزارشی is_complete=true داشته باشد (وگرنه ناتمام)

overall_completion_pct (سطح Plan) = میانگین وزنی progress% همه Taskها
trend (سطح Subject) = مقایسه completion%/score% با Plan(های) قبلی همان subject:
  بهبود >۱۰٪ → improving | افت >۱۰٪ → declining | وگرنه stable
priority پیشنهادی = قانون ساده بر پایه completion% و trend
  (مثلاً completion<70% و declining → high)
```

**مثال محاسبه (سه روزه، target=60):**

| روز | correct | wrong | blank | attempted | progress تجمعی | raw_score روز | score% روز |
|---|---|---|---|---|---|---|---|
| ۱ | 12 | 6 | 3 | 21 | 21/60 | 12−2=10 | 10/21 |
| ۲ | 8 | 3 | 3 | 14 | 35/60 | 8−1=7 | 7/14 |
| ۳ | 15 | 6 | 4 | 25 | 60/60 | 15−2=13 | 13/25 |

Score کلی Plan = (Σcorrect − Σwrong/3) / Σattempted = (35−5)/60 = **50%**

## ۵. احراز هویت

**مشاور:**
1. فرم لاگین (email+password) → بک‌اند با bcrypt چک می‌کند → JWT برمی‌گرداند.
2. React توکن را در `localStorage` نگه می‌دارد و در هدر `Authorization: Bearer` می‌فرستد.
3. حساب مشاور با seed دستی ساخته می‌شود (بدون فرم Signup عمومی).

**دانش‌آموز:**
1. مشاور برای هر دانش‌آموز یک PIN چهار رقمی تنظیم/تولید می‌کند → لینک اختصاصی `/s/<access_token>` ساخته می‌شود.
2. دانش‌آموز لینک را باز می‌کند → صفحه ورود PIN → بک‌اند `access_token` را پیدا کرده، PIN را با `pin_hash` مقایسه می‌کند.
3. در صورت صحت، کوکی session (HttpOnly، انقضای ۳۰ روزه) ست می‌شود تا دفعات بعد PIN لازم نباشد.
4. `access_token` فقط با ری‌جنریت دستی توسط مشاور تغییر می‌کند (مثلاً در صورت لو رفتن لینک).

## ۶. جریان کاری اصلی (End-to-End)

1. **ساخت پروفایل دانش‌آموز:** نام، رشته، پایه، هدف/رتبه، تاریخ کنکور + تعریف درس‌ها (سطح، منبع، توضیح).
2. **ساخت Plan:** مشاور بازه دلخواه (۱ تا n روز، بدون محدودیت به ۷ روز) و Taskها را تعریف می‌کند — بدون ساعت‌بندی (فقط «این کارها را در این بازه انجام بده»).
3. **گزارش روزانه دانش‌آموز:** برای هر Task مقدار همان روز را وارد می‌کند (تکمیل/عدم تکمیل برای study، درست/غلط/نزده برای test) + Note اختیاری.
4. **Progress Tracking:** نوار پیشرفت هر Subject و کلی Plan، به‌صورت synchronous بعد از هر گزارش محاسبه می‌شود (بدون cache/صف — حجم داده کم است).
5. **Dashboard مشاور:** لیست دانش‌آموزان با Plan فعلی، درصد پیشرفت، وضعیت رنگی (🟢🟡🔴).
6. **End-of-Plan Analysis:** پس از پایان بازه، `plan_analyses` تولید می‌شود (اعداد deterministic + `ai_notes` کیفی از LLM).
7. **AI Suggestions:** بر اساس تحلیل، `priority` هر Subject تعیین می‌شود (قانون ساده).
8. **Generate Next Plan:** یک `study_plans` جدید با `status=draft` و Taskهای پیشنهادی AI ساخته می‌شود.
9. **Counselor Editing:** مشاور Taskها را ویرایش/حذف/اضافه می‌کند؛ `Approve Plan` وضعیت را به `active` می‌برد.
10. **Student View:** دانش‌آموز Plan تایید‌شده را بدون ساعت‌بندی می‌بیند.
11. **Copy Message:** پیام آماده فارسی برای ارسال به دانش‌آموز، به‌صورت on-the-fly از روی Plan فعال تولید می‌شود (ذخیره نمی‌شود).
12. **Data History:** زنجیره `previous_plan_id` تاریخچه کامل هر دانش‌آموز (Planها، گزارش‌ها، تحلیل‌ها) را قابل بازیابی می‌کند.

## ۷. طراحی لایه AI

**اصل تفکیک:** هر عدد قابل‌محاسبه دقیق، در کد Go محاسبه می‌شود (نه LLM). LLM فقط برای تولید متن کیفی به‌کار می‌رود:

- **Deterministic (کد):** completion%، score%، trend، priority پیشنهادی.
- **LLM:** `ai_notes` (توضیح کیفی کوتاه بر پایه اعداد + noteهای دانش‌آموز)، حجم Task پیشنهادی برای Plan بعدی (با sanity-check کد که خروجی را به بازه منطقی محدود می‌کند، مثلاً حداکثر ۱٫۵ برابر target قبلی)، و متن نهایی Copy Message.

**مدیریت خطا:** اگر AI Service در دسترس نباشد، تحلیل عددی (deterministic) همچنان نمایش داده می‌شود؛ فقط `ai_notes` خالی/«تحلیل کیفی در دسترس نیست» نشان داده می‌شود و مشاور می‌تواند دستی retry بزند.

## ۸. خلاصه API

```text
مشاور:
  POST /students
  POST /students/:id/subjects
  POST /students/:id/plans
  POST /plans/:id/tasks
  GET  /dashboard
  GET  /plans/:id/analysis
  POST /plans/:id/generate-next
  PATCH /tasks/:id
  POST /plans/:id/approve
  GET  /plans/:id/copy-message

دانش‌آموز:
  GET  /s/:access_token
  POST /s/:access_token/verify-pin
  GET  /s/me/plan
  POST /s/me/reports
```

## ۹. خارج از محدوده V1

- تعیین ساعت مطالعه توسط سیستم
- تصمیم نهایی خودکار درباره برنامه (همیشه نیاز به تایید مشاور)
- تشخیص وضعیت روانی دانش‌آموز یا حدس علت افت بدون evidence
- توصیه پزشکی/روان‌شناختی یا پیش‌بینی قطعی رتبه کنکور
- چند-مشاوره (Multi-tenant)
- پنل والدین
- PDF export (فقط Copy Message متنی)
- صف/Worker جداگانه برای پردازش AI (synchronous کافی است در این مقیاس)
- اعلان/یادآوری خودکار به دانش‌آموز در صورت گزارش‌ندادن
- Signup عمومی برای مشاور

## ۱۰. معیار موفقیت MVP

هدف این نیست که AI بهترین برنامه کنکور دنیا را بنویسد؛ هدف این است که مشاور واقعاً هر هفته از این ابزار استفاده کند و زمان مدیریت دانش‌آموزانش کاهش پیدا کند.
