# Test results — 2026-12-28

## Bengali
Known text: "আসসালামু আলাইকুম বস। আমি এখন থেকে শুধু বাংলা আর ইংরেজি ভাষায় স্পষ্টভাবে লিখব। আজ ঢাকার আবহাওয়া খুব সুন্দর, আর আমরা একসাথে কাজ করব।"
Hex output: "আসসালামু আলাইকুম বস আমি এখন থেকে শুধু বাংলা আর ইংরেজি ভাষায় স্পষ্টভাবে লিখবো আজ ঢাকার আবহাওয়া খুব সুন্দর আর আমরা একসাথে কাজ করবো"
Every word correct; no punctuation, colloquial spelling (লিখবো/করবো).
Human Bengali sample: coherent, minor error (চৌবিশে for চব্বিশে).

## English
Known text: "Hello Boss. From now on I will transcribe only Bengali and English, clearly and with correct spelling. The weather in Dhaka is beautiful today."
Hex output: "Hello boss. From now on I will transcribe only Bengali and English. Clearly and with correct spelling, the weather in Dhaka is beautiful today."
Every word correct; casing/punctuation differ.
Human English sample: all words correct except a name spelling.

Clear speech is near-perfect; names, numbers and noisy audio can still
be misspelled. No model guarantees zero spelling misses.
