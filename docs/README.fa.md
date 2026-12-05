<div dir="rtl">

# NotifyCenter — راهنمای فارسی

NotifyCenter سرویسی شخصی و خودمیزبان برای مدیریت اعلان‌های درون‌برنامه‌ای (in-app) همه‌ی اپ‌ها و سایت‌های شماست. همه‌چیز در یک فایل اجرایی Go است: پنل مدیریت، API، به‌روزرسانی زنده و ویجت آماده برای سایت.

اعلان را یک‌بار در پنل می‌نویسید (یا از بک‌اند می‌فرستید). کاربران آن را به یکی از این چهار شکل می‌بینند:

| نوع | رفتار |
|---|---|
| **صندوق (inbox)** | در فهرست زیر آیکون زنگوله |
| **توست (toast)** | پاپ‌آپ کوتاه که یک‌بار نمایش داده می‌شود |
| **بنر (banner)** | نوار بالای صفحه تا وقتی کاربر ببندد |
| **مودال (modal)** | پنجره‌ی وسط صفحه؛ می‌تواند غیرقابل‌بستن باشد (مثلاً برای آپدیت اجباری) |

## امکانات

- هدف‌گیری بر اساس شناسه‌ی کاربر، پلتفرم (web، android، ios…)، زبان، برچسب و بازه‌ی نسخه‌ی اپ
- ترجمه برای هر زبان؛ جهت متن (راست‌به‌چپ یا چپ‌به‌راست) برای فارسی، کردی سورانی و عربی خودکار تشخیص داده می‌شود
- زمان‌بندی شروع و پایان، پیش‌نویس و پاک‌سازی خودکار اعلان‌های قدیمی
- آمار دیده‌شده، خوانده‌شده، کلیک و بسته‌شده برای هر اعلان و نمودار ۱۴ روزه
- پنل مدیریت موبایل‌محور، فارسی و انگلیسی، تم روشن و تیره؛ می‌توانید آن را به صفحه‌ی اصلی گوشی اضافه کنید
- به‌روزرسانی زنده با SSE؛ بدون SSE، پولینگ با ETag که برای صندوق بدون تغییر فقط `304` برمی‌گرداند
- فقط یک فایل اجرایی با SQLite؛ بدون نیاز به دیتابیس جداگانه

## نصب روی سرور (از گوشی هم می‌شود)

با یک اپ SSH مثل Termius یا JuiceSSH به سرور لینوکسی وصل شوید و این را بزنید:

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/NotifyCenter/main/scripts/install.sh | sudo bash
```

در پایان، آدرس پنل (`http://IP-سرور:8080/admin/`) و رمز عبور اولیه نمایش داده می‌شود. رمز را از بخش **تنظیمات** پنل عوض کنید. برای به‌روزرسانی همان دستور را دوباره اجرا کنید.

با داکر:

```bash
docker run -d --name notifycenter -p 8080:8080 \
  -e NC_ADMIN_PASSWORD='یک-رمز-طولانی' \
  -v notifycenter-data:/data ghcr.io/iprodev/notifycenter:latest
```

### دامنه ندارید؟

- مستقیم با `http://IP:8080` کار کنید؛ ورود به پنل روی HTTP هم کار می‌کند.
- برای HTTPS بدون دامنه می‌توانید `cloudflared tunnel --url http://localhost:8080` را اجرا کنید. یک آدرس `trycloudflare.com` می‌گیرید. در این حالت `NC_TRUST_PROXY=true` را هم تنظیم کنید.

## شروع کار

1. در پنل، بخش **اپ‌ها** → **اپ جدید**. برای هر پروژه یک اپ بسازید.
2. **کلید مخفی** (`sk_…`) فقط یک‌بار نمایش داده می‌شود؛ آن را روی سرورتان نگه دارید.
3. **کلید عمومی** (`pk_…`) را در سایت یا اپ موبایل قرار دهید.
4. دکمه‌ی **باز کردن صفحه‌ی آزمایشی** در صفحه‌ی اپ، یک صفحه‌ی نمونه‌ی متصل باز می‌کند تا بدون داشتن سایت اعلان‌ها را امتحان کنید.

## افزودن به سایت

```html
<script src="https://سرور-شما/sdk/notifycenter.js"></script>
<script>
  NotifyCenter.init({
    key: 'pk_…',
    user: 'شناسه-کاربر',   // اختیاری
    locale: 'fa',
    bell: '#bell',         // زنگوله داخل این المان؛ true = دکمه‌ی شناور
  });
</script>
```

برچسب‌های ویجت به زبان‌های فارسی، کردی (سورانی و کرمانجی)، عربی، انگلیسی، سوئدی، آلمانی و ترکی آماده‌اند.

## ارسال از بک‌اند (PHP)

```php
$ch = curl_init('https://سرور-شما/v1/notifications');
curl_setopt_array($ch, [
    CURLOPT_POST => true,
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_HTTPHEADER => [
        'Authorization: Bearer ' . getenv('NOTIFYCENTER_SECRET'),
        'Content-Type: application/json',
        'Idempotency-Key: order-' . $orderId,   // جلوگیری از ارسال تکراری
    ],
    CURLOPT_POSTFIELDS => json_encode([
        'display' => 'toast',
        'title'   => 'سفارش جدید',
        'body'    => "سفارش شماره $orderId ثبت شد.",
        'target'  => ['users' => [(string) $userId]],
        'ttl'     => 86400,
    ]),
]);
$notification = json_decode(curl_exec($ch), true);
```

## اپ موبایل (Flutter)

```dart
final res = await http.get(
  Uri.parse('https://سرور-شما/v1/inbox?user=$userId&platform=android&locale=fa&version=1.2.0'),
  headers: {'X-App-Key': 'pk_…'},
);
final inbox = jsonDecode(res.body); // {items: [...], unread: 3}
```

مستندات کامل API در [docs/API.md](API.md) است.

## انتشار نسخه از گوشی

در گیت‌هاب: **Actions → Release → Run workflow** و نسخه را وارد کنید، مثلاً `1.0.0`. فایل‌های اجرایی برای لینوکس، ویندوز، مک و FreeBSD و ایمیج داکر `ghcr.io/iprodev/notifycenter` خودکار ساخته می‌شوند.

</div>
