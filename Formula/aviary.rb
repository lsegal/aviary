# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.243'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.243/aviary_v1.0.243_darwin_arm64.tar.gz'
      sha256 '9127e5a5746ddee4a631124bdeb0187368acd391b04e7d72e61e4fe36b462bdc'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.243/aviary_v1.0.243_darwin_amd64.tar.gz'
      sha256 '6e77c42d5956fecb949f2ea5f7d395b00aeb48af1b4091aad333b0423c120e8c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.243/aviary_v1.0.243_linux_arm64.tar.gz'
      sha256 'd466dc8460f22952c535c0d16bc342810cdeda3226552afd46f909461d0d7034'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.243/aviary_v1.0.243_linux_amd64.tar.gz'
      sha256 '0924e75bbe74ac85770e5efc1029e9b83a529c519b4cfacbc0dd8aba41b2d31a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
