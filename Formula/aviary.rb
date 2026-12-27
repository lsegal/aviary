# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.329'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.329/aviary_v1.0.329_darwin_arm64.tar.gz'
      sha256 'c7120dc97e2a93c80c9c9ee724c54cb8ea57751623d88f780144a97de162242e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.329/aviary_v1.0.329_darwin_amd64.tar.gz'
      sha256 'a15808d082f901bdf4e4df845518950a6646f846634f47c25d05a500774da5b2'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.329/aviary_v1.0.329_linux_arm64.tar.gz'
      sha256 'bd58872ba19bfb5869d2334022f0ef080b640a264f33519def58adb070ba228f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.329/aviary_v1.0.329_linux_amd64.tar.gz'
      sha256 '4c0374b82d2044d6051e393924ecbe6e3a5d5ebc2c79f7caa0dc6346eb079dba'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
