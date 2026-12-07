# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.112'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.112/aviary_v1.0.112_darwin_arm64.tar.gz'
      sha256 '67449281e4600c1a5f0a4e5804e3a8572a4554704cdf8b1ba768217ed562dacf'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.112/aviary_v1.0.112_darwin_amd64.tar.gz'
      sha256 '69b147aadf4d256220787d848e8699579183b996ea41387743a878b2d1a25c8f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.112/aviary_v1.0.112_linux_arm64.tar.gz'
      sha256 '77152ea81e65ddfcd9849d033ab4845794b4fb79edf2240be0be929a2abb3f77'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.112/aviary_v1.0.112_linux_amd64.tar.gz'
      sha256 '4f1977afb8c6e53f5550ea7ef04cc7ff2353f55e81fdd13700d897a6bf7c9f1e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
