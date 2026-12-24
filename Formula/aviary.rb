# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.285'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.285/aviary_v1.0.285_darwin_arm64.tar.gz'
      sha256 '536b50799ffd6a82a5fa923c63840d953c84bdaba54694be51bdf1f0feb2e12b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.285/aviary_v1.0.285_darwin_amd64.tar.gz'
      sha256 '17f858d822734a9ad6ca1c5948b13b847de116c129d14007763318d1e3a89190'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.285/aviary_v1.0.285_linux_arm64.tar.gz'
      sha256 '38b4a1add6013e5541726c13c348550ec0361dda596c870c015abb6435b840f2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.285/aviary_v1.0.285_linux_amd64.tar.gz'
      sha256 '9608a81da8cbba7bbe40d1700f35b27f0278ea3054dfccc575c86a1e63e1fad6'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
