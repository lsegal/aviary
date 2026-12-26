# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.320'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.320/aviary_v1.0.320_darwin_arm64.tar.gz'
      sha256 '205949fbf7c642cb177cce414fa6dc65ccdbaa4b795f55360278b8ea951a1907'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.320/aviary_v1.0.320_darwin_amd64.tar.gz'
      sha256 '0aedc738d2b1da26fb194779d30f57570d24fdc14f1593eef920ca9734154cb8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.320/aviary_v1.0.320_linux_arm64.tar.gz'
      sha256 'f271f4dc08f7fad13a9524a20aee514201c6d6054bd4c3629f22e18f5687d902'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.320/aviary_v1.0.320_linux_amd64.tar.gz'
      sha256 '424e7e3084a72403f3b53dab3f9c2876fbf948fb9436ec180443b55e4db84fd5'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
