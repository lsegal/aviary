# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.104'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.104/aviary_v1.0.104_darwin_arm64.tar.gz'
      sha256 '535f604b038adab29c577a51b73227b46d068879a0c701e769c6442f839a2044'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.104/aviary_v1.0.104_darwin_amd64.tar.gz'
      sha256 '8cb5d5f3f0696375ffc9c5bb777826e9ec3468b9d99425ab60eac9e3558e3c17'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.104/aviary_v1.0.104_linux_arm64.tar.gz'
      sha256 '07c28a07abe0ade35590af41b6d8e14e9e9cfc7e4c9e707cc02e8f1911a0e767'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.104/aviary_v1.0.104_linux_amd64.tar.gz'
      sha256 '26808d1e731558730bda3c293f9ab126a3c32845b2651e9f9fcef01dab3a7506'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
