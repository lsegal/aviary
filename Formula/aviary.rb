# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.74'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.74/aviary_v1.0.74_darwin_arm64.tar.gz'
      sha256 '441e63471209769214705a795a8e5d9d28c12655032128b4688ec9bb912817fe'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.74/aviary_v1.0.74_darwin_amd64.tar.gz'
      sha256 '2cab78047f155b833c77cc5d6688ded258476c7957c6385c500310591a18710e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.74/aviary_v1.0.74_linux_arm64.tar.gz'
      sha256 '21a24aa28c139bcb237998c4be739f76d4b4814c7d45e7fa0809d3c2dee55e9d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.74/aviary_v1.0.74_linux_amd64.tar.gz'
      sha256 'bfeda4a269df6125ace467f7ddcd4623b98b9a636dceb5f74b727a2fae8cd6d0'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
