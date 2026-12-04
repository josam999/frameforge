# تشغيل FrameForge و ClipForge على ويندوز

دليل مختصر من الصفر. مكتوب لجهاز ويندوز عادي، مش محتاج كارت شاشة قوي.

## 1. ffmpeg

الاتنين محتاجين ffmpeg في الـPATH.

1. نزّل نسخة ويندوز من <https://www.gyan.dev/ffmpeg/builds/> (اختار `ffmpeg-release-essentials.zip`).
2. فك الضغط في مكان ثابت، مثلاً `C:\ffmpeg`.
3. من قائمة Start اكتب "Environment Variables" → `Edit the system environment variables` → زرار `Environment Variables`.
4. في `Path` → `Edit` → `New` → اكتب `C:\ffmpeg\bin` → OK.
5. افتح Command Prompt جديد واكتب:

```
ffmpeg -version
```

لو ظهر رقم النسخة، تمام. لو ظهر "not recognized"، اقفل النافذة وافتحها تاني.

## 2. FrameForge

1. نزّل `frameforge-windows-amd64.exe` من صفحة Releases.
2. حطه في فولدر لوحده، مثلاً `C:\FrameForge`، وسمّيه `frameforge.exe`.
3. شغّله من Command Prompt:

```
cd C:\FrameForge
frameforge.exe
```

4. افتح المتصفح على <http://127.0.0.1:8099>. الداشبورد هو اللي فيه الإعدادات والمشاريع.
5. من الإعدادات: اختار الصوت واللغة. لو مفيش مفتاح ElevenLabs، خلّي `fallback_voice` شغال عشان يستخدم صوت Google المجاني.
6. عشان يجيب فيديو حقيقي من Pixabay بدل خلفية لون، لازم تحط `pixabay_api_key` في الإعدادات. المفتاح مجاني من <https://pixabay.com/api/docs/>.

ملاحظات:
- أول تشغيل بينزّل خط عربي (Tajawal) في فولدر `data\fonts`. محتاج نت أول مرة.
- كل المشاريع والملفات بتتخزن في فولدر `data` جنب البرنامج.

## 3. Python و ClipForge

ClipForge بيستخدم Python صغير للتفريغ الصوتي (faster-whisper)، فمحتاج Python مرة واحدة.

1. نزّل Python 3.11 أو أحدث من <https://www.python.org/downloads/windows/>. وقت التثبيت علّم على `Add python.exe to PATH`.
2. افتح Command Prompt واكتب:

```
python --version
pip install --upgrade pip
pip install faster-whisper
```

3. نزّل `clipforge-windows-amd64.exe` من صفحة Releases وحطه في نفس فولدر FrameForge.
4. محتاج كمان ملف `sidecar\asr.py` من الريبو (موجود في فولدر `sidecar`). حط الفولدر جنب البرنامج.
5. أول مرة هينزّل موديل التفريغ (موديل `small` حوالي 480 ميجا). محتاج نت مرة واحدة.

## 4. أول فيديو

```
cd C:\FrameForge
clipforge.exe -input "C:\videos\lecture.mp4" -out "C:\videos\clips" -clips 2 -min 20 -max 40 -sidecar "C:\FrameForge\sidecar\asr.py"
```

- `-input` الفيديو الطويل، `-out` فولدر المقاطع.
- `-clips` عدد المقاطع، `-min` و `-max` طول المقطع بالثواني.
- `-fit` لو عايز تحتفظ بالفريم كامل بخلفية مموّهة بدل القص على النص.
- `-fix` لتصحيح أسماء أو كلمات الـASR بيسمعها غلط:

```
clipforge.exe -input lecture.mp4 -out clips -fix "فرين فورج=FrameForge,ووكلب فوج=ClipForge"
```

- `-refresh` يعيد التفريغ من الأول لو غيّرت حاجة.

## 5. لو حصلت مشكلة

- **"ffmpeg not found"**: الـPATH مش متظبط. اقفل النافذة وافتحها تاني، أو اكتب المسار الكامل لـffmpeg.
- **الكابشن بيطلع مربعات**: معناها إن الخط العربي مش موجود. البرنامج بينزّله تلقائي أول مرة؛ لو النت مقطوع نزّله يدوي وحطه في `%LOCALAPPDATA%\clipforge-fonts`.
- **التفريغ بطيء**: الموديل `small` هو الأنسب لجهاز ضعيف. موديلات أكبر أبطأ بكتير. خلي الفيديو قصير في التجربة الأولى.
- **"could not read this video"**: الفيديو مش بصيغة مدعومة؛ حوّله لـmp4 بـffmpeg الأول.

## 6. اللي لسه مش متأكد منه

- البيلد لويندوز اتعمل cross-compile من لينكس واتأكد إنه بيتبني، لكن لسه ماتشغّلش على ويندوز فعليًا. لو ظهر أي خطأ، ابعته بالتقسيمة اللي فيه.
- تسريع الرندر بكارت الشاشة (NVENC) بيشتغل لو الـffmpeg اللي عندك مبني بيه، وإلا بيرجع للـCPU تلقائيًا.
