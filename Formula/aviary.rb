# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.122'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.122/aviary_v1.0.122_darwin_arm64.tar.gz'
      sha256 '8dfb925b10a1ca8ed5f09ac710d1cc057c5c0ef26e77e1c01854d1fa083b8642'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.122/aviary_v1.0.122_darwin_amd64.tar.gz'
      sha256 '9a92e6d9feae84027e51e0ddc2835747df3788238fccf8572c803e980f43c70c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.122/aviary_v1.0.122_linux_arm64.tar.gz'
      sha256 '21a7f2b510ff380d37b17b4f2895cd30896092f3e948fc1139a919255b41d014'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.122/aviary_v1.0.122_linux_amd64.tar.gz'
      sha256 '4cdbc2b202fbdcad8c55d5167800d0e75079b0bff0309244803df3828f458ce5'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
