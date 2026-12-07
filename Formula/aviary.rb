# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.105'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.105/aviary_v1.0.105_darwin_arm64.tar.gz'
      sha256 '59621bea50d8d1c764c11f3427b8090f9dc061bd615de5e8c426ed8d9a6e4d48'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.105/aviary_v1.0.105_darwin_amd64.tar.gz'
      sha256 '1e706f9c17d1626553974e2b2a6261c45b075342a806d6826ae5e03d7f2ef594'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.105/aviary_v1.0.105_linux_arm64.tar.gz'
      sha256 'fd38e6828f971731d2b762fe26dd41116a20306034ad5a825ef45e767c35519e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.105/aviary_v1.0.105_linux_amd64.tar.gz'
      sha256 '3edb3b2e67b5e6ca7a4f184b78723307c0b7bf2871418ccd357b9f901780ae6e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
