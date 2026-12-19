# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.225'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.225/aviary_v1.0.225_darwin_arm64.tar.gz'
      sha256 '745dd08709e0b2920c0dbc174bcccf8ed43b19f3c553e175493ee451f45545fe'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.225/aviary_v1.0.225_darwin_amd64.tar.gz'
      sha256 'ca22b0ce20212b843b57d221ff12a7c6d05f3285437f95891e39195dedfe5f59'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.225/aviary_v1.0.225_linux_arm64.tar.gz'
      sha256 'fb4121bc2a820f4a08161c10c7411e765d93a8f86d6881f460b91109729f8fee'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.225/aviary_v1.0.225_linux_amd64.tar.gz'
      sha256 '1bf340b01b335af361dfefc494b74399449f8e4bc2b248065cd4390c0252c18a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
