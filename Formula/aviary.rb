# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.93'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.93/aviary_v1.0.93_darwin_arm64.tar.gz'
      sha256 '6c46e25ccdea0889f34d2d5c5e675ea97078dbd961485287626aef340e316b61'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.93/aviary_v1.0.93_darwin_amd64.tar.gz'
      sha256 'a622d7019b73405e5a037e61737c07e1370e98d4a9a64101dcf8a1ea82a266df'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.93/aviary_v1.0.93_linux_arm64.tar.gz'
      sha256 '9db5d39002fd10469dd8fb4d155803183e89c646e65b9d9444d7ac41ad08cc2c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.93/aviary_v1.0.93_linux_amd64.tar.gz'
      sha256 '111c39586ff0b6cda85fd70aba098044e582413555ea95e013b25cf12788f789'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
