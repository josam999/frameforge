# FAQ

**Does it cost money?**
The software is free (MIT). The APIs are not, but you choose them. Gemini, Pexels and Pixabay have free tiers. Narration can be entirely free with the built-in Edge or Google voice; ElevenLabs is only needed if you want their voices. The dashboard has no paid tiers, no accounts, no telemetry.

**Do I need API keys at all?**
No. With no keys you get colour-card visuals and the free Google voice, so you can see the whole flow work before you sign up for anything. Add a Gemini key to get real scene planning and a Pixabay or Pexels key for real footage.

**Does my script or my video leave my machine?**
Only to the services the app needs: the script text goes to Gemini for planning (or to your OpenAI-compatible provider), search keywords go to Pexels/Pixabay and, when the keywords are not English, to Google Translate to translate them, narration text goes to the voice service you use (ElevenLabs, Microsoft's free Edge voice, or Google's free translate voice), and the recommended fonts are downloaded from the Google Fonts repository on GitHub. Nothing else leaves the machine, and there is no analytics code in the project.

**Can it run on my phone?**
That is what the `phone` performance profile and the Termux guide are for. Be honest with yourself about the trade-off: a phone renders slower than a laptop, and a long video will take minutes. Start with a 3 to 5 scene script. The Termux steps in the README have not been verified on a real phone yet, so expect to hit a rough edge and please open an issue if you do.

**Windows?**
The Go code builds on Windows and ffmpeg exists for Windows, but this project has only been exercised on Linux. WSL works and is the safer bet. Treat native Windows as untested.

**Why not Docker?**
Because the point is a single binary you can drop on a weak machine or a phone. If you want Docker anyway, a two-line Dockerfile is enough: build the binary, copy it plus ffmpeg into the image, expose 8080.

**How much RAM does it use?**
About 13 MB idle in the measured runs, with a 1 MB cap on request bodies. Rendering memory is ffmpeg's, and the `phone` and `low` profiles keep that small.

**The Arabic voice sounds robotic. Why?**
That is Google's free translate voice, which the app uses when the Microsoft one fails or is switched off. The Microsoft voice (Edge TTS) is the better free one and is on by default; the project log says which voice each scene used. If every scene says the Microsoft voice failed, check Settings > voice name, or leave the field empty for the default voice of the script's language.
Real. Captions are shaped through libass with a proper Arabic font (Tajawal or Amiri download with one click), and the timing is word by word against the narration. If your build of ffmpeg lacks libass, captions fall back to plain text and Arabic will look broken; that is a build problem, not a font problem.

**Can it post for me?**
YouTube upload (private by default) and TikTok as a draft in your app inbox are built in and need your own OAuth app. They are optional and untested in the wild. Instagram Reels publishing exists behind a toggle and is even less tested.

**Is there a login on the dashboard?**
No. It binds to `127.0.0.1` by default, which means only your machine can reach it. If you start it with `-addr 0.0.0.0:8080`, anyone on your network can use it and your saved keys, so only do that on a network you trust.

**Where are my settings and videos?**
In the `data` folder next to the program: `data/settings.json` (mode 0600) and `data/projects/<id>/`. Copy that folder when you move to a new build, or you start with empty settings.

**Can I use what it makes commercially?**
The code is MIT. The footage is whatever license the stock site gives it, and the voice is whatever your voice provider's terms allow. Check those two, they are the real constraint.

**Something failed. What do I paste in an issue?**
The project log from the project page, your OS, `ffmpeg -version` first line, and whether it was a computer or a phone. Never paste a key.
