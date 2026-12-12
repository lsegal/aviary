# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.166'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.166/aviary_v1.0.166_darwin_arm64.tar.gz'
      sha256 'da13d1dd9d7598a151d0cbbaa7a6460f6b1b00632f09f979675a4f64597a9fa0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.166/aviary_v1.0.166_darwin_amd64.tar.gz'
      sha256 '7a07a64abf54db0d95d73ee88c90084be2b4ab95266a9418c4a5f6716139a274'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.166/aviary_v1.0.166_linux_arm64.tar.gz'
      sha256 '9b9df3caeb1bfb70d0c8655ef6a5cffd64e0285f8c8472ffc248a7f0d2731e6e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.166/aviary_v1.0.166_linux_amd64.tar.gz'
      sha256 '769dc93c8a06ae3e15825a22b13a1e5eb7595e10bacafeef7b13506dcd0b82ab'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
